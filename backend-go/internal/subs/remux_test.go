package subs

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// makeSample writes a short clip in the requested codec and pixel format.
func makeSample(t *testing.T, path, vcodec, pixFmt string) {
	t.Helper()
	args := []string{"-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=10:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
		"-c:v", vcodec, "-pix_fmt", pixFmt, "-c:a", "aac", path}
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg sample (%s/%s): %v: %s", vcodec, pixFmt, err, out)
	}
}

func probe(t *testing.T, path string) (codec, pixFmt string) {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_name,pix_fmt", "-of", "json", path).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	var parsed struct {
		Streams []struct {
			CodecName string `json:"codec_name"`
			PixFmt    string `json:"pix_fmt"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.Streams) == 0 {
		t.Fatalf("ffprobe json: %v (%s)", err, out)
	}
	return strings.ToLower(parsed.Streams[0].CodecName), strings.ToLower(parsed.Streams[0].PixFmt)
}

func remux(t *testing.T, vcodec, pixFmt string, encode bool) (codec, outPix string, srcSize, outSize int64) {
	t.Helper()
	if !HasFFmpeg() {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	src, out := filepath.Join(dir, "src.mkv"), filepath.Join(dir, "out.mp4")
	makeSample(t, src, vcodec, pixFmt)
	if err := RemuxToMP4(context.Background(), src, out, encode, "", nil); err != nil {
		t.Fatalf("remux: %v", err)
	}
	codec, outPix = probe(t, out)
	si, _ := os.Stat(src)
	oi, _ := os.Stat(out)
	return codec, outPix, si.Size(), oi.Size()
}

// The upload rewrap stays a rewrap whatever the codec: seconds, not minutes.
// Browsers that can play H.265 get their preview straight away.
func TestRemuxToMP4UploadKeepsVideo(t *testing.T) {
	if codec, pix, _, _ := remux(t, "libx265", "yuv420p10le", false); codec != "hevc" || pix != "yuv420p10le" {
		t.Fatalf("got %s/%s, want the source's hevc/yuv420p10le untouched", codec, pix)
	}
}

// Asked to convert, a 10-bit H.265 source becomes 8-bit H.264.
func TestRemuxToMP4ConvertEncodesUnplayableVideo(t *testing.T) {
	if codec, pix, _, _ := remux(t, "libx265", "yuv420p10le", true); codec != "h264" || pix != "yuv420p" {
		t.Fatalf("got %s/%s, want h264/yuv420p", codec, pix)
	}
}

// 10-bit H.264 (Hi10P) is just as unplayable, and is common in fansub releases.
func TestRemuxToMP4ConvertEncodesTenBitH264(t *testing.T) {
	if _, pix, _, _ := remux(t, "libx264", "yuv420p10le", true); pix != "yuv420p" {
		t.Fatalf("got %s, want yuv420p", pix)
	}
}

// Converting a file that already plays is a copy, not a pointless re-encode.
func TestRemuxToMP4ConvertCopiesPlayableVideo(t *testing.T) {
	codec, pix, src, out := remux(t, "libx264", "yuv420p", true)
	if codec != "h264" || pix != "yuv420p" {
		t.Fatalf("got %s/%s, want h264/yuv420p", codec, pix)
	}
	// A copy keeps the source's frame bytes; an encode would not.
	if out < src/3 {
		t.Fatalf("output %d B is far smaller than source %d B, video was re-encoded", out, src)
	}
}
