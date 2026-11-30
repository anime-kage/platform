package subs

import "testing"

func TestIsDrawing(t *testing.T) {
	for text, want := range map[string]bool{
		"m 0 0 l 200 0 200 65 0 65":         true,
		"m 0 0 l 55 0 55 8 0 8":             true,
		"m 10.5 -3 b 20 0 30 0 40 10 l 0 0": true,
		"M 0 0 L 100 0 100 100 0 100":       true,
		"m":                                 false,
		"m 0":                               false,
		"Mmm, I see.":                       false,
		"m 3 apples":                        false,
		"Line 2":                            false,
		"":                                  false,
	} {
		if got := IsDrawing(text); got != want {
			t.Errorf("IsDrawing(%q) = %v, want %v", text, got, want)
		}
	}
	got := dropDrawings([]Event{{Idx: 0, Text: "Hello"}, {Idx: 1, Text: "m 0 0 l 1 0 1 1 0 1"}, {Idx: 2, Text: "Bye"}})
	if len(got) != 2 || got[1].Text != "Bye" || got[1].Idx != 1 {
		t.Fatalf("dropDrawings = %+v", got)
	}
}

func TestParseASSSkipsDrawings(t *testing.T) {
	ass := "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:02.00,Sign,,0,0,0,,{\\p1}m 0 0 l 200 0 200 65 0 65{\\p0}\n" +
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Hello there\n"
	events, err := ParseASS([]byte(ass))
	if err != nil || len(events) != 1 || events[0].Text != "Hello there" || events[0].Idx != 0 {
		t.Fatalf("ParseASS = %+v, %v", events, err)
	}
}
