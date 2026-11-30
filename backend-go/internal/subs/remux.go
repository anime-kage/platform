package subs

// Rewrapping an uploaded MKV as MP4.
//
// Most of what translators upload is Matroska, and no browser will play it:
// Firefox refuses the container outright and Chrome is unreliable with H.264 in
// MKV. That breaks the preview on the translator page, and the preview is how
// they check they uploaded the right episode at all.
//
// The fix is a rewrap, not a re-encode. The video stream is copied bit for bit,
// so this costs seconds-to-minutes of I/O rather than the ~9 minutes of CPU a
// burn costs — the expensive part is moving the bytes, not compressing them.
// Nothing is lost in the swap: the EN subtitle is lifted out of the MKV into
// subtitle_events at ingest, before this runs, and the RO track is ours.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// mp4VideoOK is the video every browser plays, so a conversion copies it as is.
//
// Only used when a conversion is asked for (encodeVideo). A translator uploaded
// a 1080p H.265 Main 10 episode: the rewrap produced a valid MP4 that Brave
// played and Firefox refused ("Video format or MIME type is not supported").
// Rather than convert every such upload for every browser, the editor offers a
// button when its own player cannot play the file, and that conversion lands
// here. 10-bit is excluded even as H.264 (Hi10P, common in fansub releases):
// browsers decode neither.
var mp4VideoOK = map[string]bool{"h264": true}

// mp4PixFmtOK are the 8-bit pixel formats a browser can decode.
var mp4PixFmtOK = map[string]bool{"yuv420p": true, "yuvj420p": true}

// mp4AudioOK is the audio this rewrap can copy straight through.
//
// Deliberately narrow. MP4 can legally carry AC-3, E-AC-3 and ALAC, but no
// browser decodes them from an MP4 — and a "converted" file that still doesn't
// play in the preview would defeat the entire point of converting it. Anything
// outside this set is transcoded to AAC, which is cheap next to the video.
var mp4AudioOK = map[string]bool{"aac": true, "mp3": true}

// RemuxToMP4 rewraps src into an MP4 at outPath, copying the video stream.
//
// With encodeVideo it converts instead: video that is not already 8-bit H.264 is
// encoded to it, the same target the subtitle burn uses. That takes minutes on a
// full episode rather than seconds, which is why it only runs when someone asks.
//
// src may be a local path or an https URL — ffmpeg reads range requests, so a
// presigned R2 URL works as an input unchanged and the source never has to be
// downloaded to disk first.
//
// onProgress, if non-nil, gets a 0..1 fraction from ffmpeg's own -progress
// stream. A rewrap is fast, but "fast" on a 1.5 GB file pulled from a bucket is
// still minutes, and an unmoving bar reads as a hang.
func RemuxToMP4(ctx context.Context, src, outPath string, encodeVideo bool, audioLang string, onProgress func(float64)) error {
	totalMs, err := durationMs(ctx, src)
	if err != nil {
		// No denominator means no percentage, which is worth less than the file.
		totalMs = 0
	}

	track := audioTrack(ctx, src, audioLang)
	audio := "copy"
	if codec, cerr := probeAudioCodec(ctx, src, track); cerr != nil || !mp4AudioOK[codec] {
		audio = "aac"
	}

	// When asked to convert, a probe failure encodes rather than copies: the
	// conversion exists because the file does not play, so the doubtful case
	// takes the slow, safe road. The result replaces the release's video, so it
	// keeps the source resolution and a CRF close to visually lossless; the burn
	// at publish re-encodes from here anyway.
	video := "copy"
	if encodeVideo {
		if codec, pixFmt, verr := probeVideoStream(ctx, src); verr != nil || !mp4VideoOK[codec] || !mp4PixFmtOK[pixFmt] {
			video = "libx264"
		}
	}

	args := []string{
		"-n", "10", // nice: the API shares these four cores
		"ffmpeg", "-nostdin", "-v", "error", "-y",
		"-i", src,
		// First video and (optional) the Japanese audio (audio.go). -sn drops the source's own
		// subtitle tracks — a fansub MKV typically carries a dozen ASS tracks and
		// as many font attachments, none of which belong in the preview copy, and
		// the one we care about is already in subtitle_events.
		"-map", "0:v:0", "-map", fmt.Sprintf("0:a:%d?", track), "-sn", "-dn",
	}
	if video == "copy" {
		args = append(args, "-c:v", "copy")
	} else {
		// veryfast keeps a 24 minute episode to minutes rather than an hour on a
		// box that also answers HTTP; yuv420p is what makes the result playable.
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p")
	}
	if audio == "copy" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "192k", "-ac", "2") // stereo: see burn.go
	}
	args = append(args,
		// +faststart moves the moov atom to the front in a second pass. Without it
		// the player must fetch the whole file before it can start and seeking
		// breaks — which is exactly the preview experience we are here to fix.
		"-movflags", "+faststart",
		"-progress", "pipe:1", "-nostats",
		"-f", "mp4", outPath,
	)

	cmd := exec.CommandContext(ctx, "nice", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg remux pipe: %w", err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg remux start: %w", err)
	}
	readProgress(stdout, totalMs, onProgress)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg remux: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if onProgress != nil {
		onProgress(1)
	}
	return nil
}

// probeVideoStream reports the codec and pixel format of the first video stream.
// An error, or a source with no video at all, leaves the caller to encode.
func probeVideoStream(ctx context.Context, src string) (codec, pixFmt string, err error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-select_streams", "v:0", "-show_entries", "stream=codec_name,pix_fmt",
		"-of", "json", src).Output()
	if err != nil {
		return "", "", fmt.Errorf("ffprobe video: %w", err)
	}
	var parsed struct {
		Streams []struct {
			CodecName string `json:"codec_name"`
			PixFmt    string `json:"pix_fmt"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return "", "", fmt.Errorf("ffprobe video json: %w", err)
	}
	if len(parsed.Streams) == 0 {
		return "", "", errors.New("source has no video stream")
	}
	return strings.ToLower(parsed.Streams[0].CodecName), strings.ToLower(parsed.Streams[0].PixFmt), nil
}

// probeAudioCodec reports the codec of audio track `track` (the one kept, see
// audio.go), or "" when the source has no audio (in which case there is
// nothing to transcode and the caller's fallback to AAC is harmless — the
// optional -map simply matches nothing).
func probeAudioCodec(ctx context.Context, src string, track int) (string, error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-select_streams", fmt.Sprintf("a:%d", track), "-show_entries", "stream=codec_name",
		"-of", "json", src).Output()
	if err != nil {
		return "", fmt.Errorf("ffprobe audio: %w", err)
	}
	var parsed struct {
		Streams []struct {
			CodecName string `json:"codec_name"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return "", fmt.Errorf("ffprobe audio json: %w", err)
	}
	if len(parsed.Streams) == 0 {
		return "", nil
	}
	return strings.ToLower(parsed.Streams[0].CodecName), nil
}
