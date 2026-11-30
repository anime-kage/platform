package subs

import "testing"

func TestTrackIn(t *testing.T) {
	for _, c := range []struct {
		langs []string
		lang  string
		want  int
	}{
		{[]string{"eng", "jpn"}, "jpn", 1}, // a Netflix dual-audio rip: the dub first
		{[]string{"eng", "jpn"}, "", 1},    // Japanese unless said otherwise
		{[]string{"jpn", "eng"}, "jpn", 0},
		{[]string{"jpn", "eng"}, "eng", 1}, // a series whose original audio is English
		{[]string{"ja"}, "jpn", 0},
		{[]string{"", ""}, "jpn", 0}, // untagged: the first, as before
		{nil, "jpn", 0},
		{[]string{"eng", "spa", "JPN"}, "jpn", 2},
	} {
		if got := trackIn(c.langs, c.lang); got != c.want {
			t.Errorf("trackIn(%v, %q) = %d, want %d", c.langs, c.lang, got, c.want)
		}
	}
}
