package subs

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
)

// audioTrack answers which audio track to keep, counted among the audio
// tracks only (ffmpeg's 0:a:N): the one in lang ("jpn", the default when
// empty, or "eng" for a series whose original audio is English). A web
// release labelled "Dual-Audio" often puts the English dub first, and keeping
// the first track would publish the dub under Romanian subtitles. With no
// track tagged in that language, or when the probe fails, the first track.
func audioTrack(ctx context.Context, src, lang string) int {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-select_streams", "a", "-show_entries", "stream_tags=language",
		"-of", "json", src).Output()
	if err != nil {
		return 0
	}
	var parsed struct {
		Streams []struct {
			Tags struct {
				Language string `json:"language"`
			} `json:"tags"`
		} `json:"streams"`
	}
	if json.Unmarshal(out, &parsed) != nil {
		return 0
	}
	langs := make([]string, len(parsed.Streams))
	for i, s := range parsed.Streams {
		langs[i] = s.Tags.Language
	}
	return trackIn(langs, lang)
}

var langCodes = map[string][]string{
	"jpn": {"jpn", "ja", "jp", "japanese"},
	"eng": {"eng", "en", "english"},
}

// trackIn is the position of the first track in lang among langs, 0 when none.
func trackIn(langs []string, lang string) int {
	codes, ok := langCodes[lang]
	if !ok {
		codes = langCodes["jpn"]
	}
	for i, l := range langs {
		for _, c := range codes {
			if strings.EqualFold(l, c) {
				return i
			}
		}
	}
	return 0
}
