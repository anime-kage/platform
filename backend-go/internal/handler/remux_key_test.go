package handler

import (
	"testing"
	"time"
)

// The worker deletes the source key after writing the result. For a conversion
// requested from the editor the source is already .mp4, so the result must get
// a different name, or the delete destroys the only copy of the episode.
func TestRemuxedKeyNeverReturnsTheSource(t *testing.T) {
	now := time.Unix(1790440000, 0)
	cases := map[string]string{
		"video-uploads/210/abc.mkv": "video-uploads/210/abc.mp4",
		"video-uploads/210/abc.m4v": "video-uploads/210/abc.mp4",
	}
	for in, want := range cases {
		if got := remuxedKey(in, now); got != want {
			t.Errorf("remuxedKey(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"video-uploads/210/abc.mp4", "video-uploads/210/abc-ts1.mp4"} {
		got := remuxedKey(in, now)
		if got == in {
			t.Errorf("remuxedKey(%q) returned the source key: the delete would remove the video", in)
		}
		if got[len(got)-4:] != ".mp4" {
			t.Errorf("remuxedKey(%q) = %q, want an .mp4 name", in, got)
		}
	}
}
