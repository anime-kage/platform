package subs

import (
	"context"
	"os"
	"os/exec"
	"testing"
)

func lines(n int) []Event { return make([]Event, n) }

func TestChooseTrack(t *testing.T) {
	for _, c := range []struct {
		name  string
		cands []trackCandidate
		want  int
	}{
		{"signs first, dialogue second (the October 2026 case)",
			[]trackCandidate{{signs: true, events: lines(35)}, {events: lines(320)}}, 1},
		{"untitled short track before the full one: most lines wins",
			[]trackCandidate{{events: lines(35)}, {events: lines(320)}}, 1},
		{"plain over SDH when close",
			[]trackCandidate{{sdh: true, events: lines(360)}, {events: lines(320)}}, 1},
		{"SDH when plain is much shorter",
			[]trackCandidate{{sdh: true, events: lines(360)}, {events: lines(40)}}, 0},
		{"only a signs track: better than nothing",
			[]trackCandidate{{signs: true, events: lines(35)}}, 0},
		{"empty tracks are skipped",
			[]trackCandidate{{events: nil}, {events: lines(10)}}, 1},
		{"nothing at all", []trackCandidate{{}, {}}, -1},
	} {
		if got := chooseTrack(c.cands); got != c.want {
			t.Errorf("%s: chooseTrack = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestEnglishTracks(t *testing.T) {
	mk := func(idx int, codec, lang, title string, forced int) probeStream {
		var s probeStream
		s.Index, s.CodecName, s.Tags.Language, s.Tags.Title, s.Disposition.Forced = idx, codec, lang, title, forced
		return s
	}
	got := englishTracks([]probeStream{
		mk(2, "ass", "eng", "English [Signs & Songs]", 1),
		mk(3, "ass", "eng", "English", 0),
		mk(4, "ass", "spa", "Español", 0),
		mk(5, "hdmv_pgs_subtitle", "eng", "English", 0),
	})
	if len(got) != 2 || got[0].index != 2 || !got[0].signs || got[1].index != 3 || got[1].signs {
		t.Fatalf("englishTracks = %+v", got)
	}
}

// The real thing: a file whose first English track is signs only.
func TestExtractEmbeddedPicksDialogue(t *testing.T) {
	if !HasFFmpeg() {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	signs := dir + "/signs.srt"
	dialogue := dir + "/dialogue.srt"
	writeFile(t, signs, "1\n00:00:00,500 --> 00:00:01,500\nEPISODE TITLE\n\n")
	writeFile(t, dialogue, "1\n00:00:00,200 --> 00:00:01,000\nWhere are you going?\n\n"+
		"2\n00:00:01,100 --> 00:00:01,900\nHome. It's late.\n\n3\n00:00:02,000 --> 00:00:02,800\nWait for me!\n\n")
	video := dir + "/ep.mkv"
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=64x36:d=3",
		"-i", signs, "-i", dialogue,
		"-map", "0:v", "-map", "1:0", "-map", "2:0", "-c:v", "libx264", "-c:s", "ass",
		"-metadata:s:s:0", "language=eng", "-metadata:s:s:0", "title=English [Signs & Songs]", "-disposition:s:0", "forced",
		"-metadata:s:s:1", "language=eng", "-metadata:s:s:1", "title=English",
		video)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make test file: %v %s", err, out)
	}
	events, err := ExtractEmbedded(context.Background(), video)
	if err != nil || len(events) != 3 || events[0].Text != "Where are you going?" {
		t.Fatalf("ExtractEmbedded = %+v, %v", events, err)
	}
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
