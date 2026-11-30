package subs

import (
	"strings"
	"testing"
)

var positioned = []Event{
	{StartMs: 1000, EndMs: 2000, Text: "jos"},
	{StartMs: 3000, EndMs: 4000, Text: "sus", Align: 8},
}

func TestWriteVTTPlacesTopLines(t *testing.T) {
	out := WriteVTT(positioned)
	if !strings.Contains(out, "00:00:03.000 --> 00:00:04.000 line:5%\nsus") {
		t.Fatalf("top line not placed:\n%s", out)
	}
	if !strings.Contains(out, "00:00:01.000 --> 00:00:02.000\njos") {
		t.Fatalf("bottom line changed:\n%s", out)
	}
}

func TestWriteSRTPlacesTopLines(t *testing.T) {
	out := WriteSRT(positioned)
	if !strings.Contains(out, "\n{\\an8}sus\n") || strings.Contains(out, "{\\an8}jos") {
		t.Fatalf("want only the top line tagged:\n%s", out)
	}
}

func TestWriteASSPlacesTopLines(t *testing.T) {
	out := WriteASS([]Event{{StartMs: 0, EndMs: 1000, Text: "sus {cu acolade}", Align: 8}})
	line := out[strings.Index(out, "Dialogue:"):]
	if !strings.Contains(line, ",,{\\an8}") {
		t.Fatalf("top tag missing or escaped:\n%s", line)
	}
	if strings.Count(line, "{\\an8}") != 1 {
		t.Fatalf("tag should appear once:\n%s", line)
	}
}

func TestPlacementGrid(t *testing.T) {
	for _, tt := range []struct {
		align int
		ass   string
		vtt   string
	}{
		{0, "", ""},
		{2, "", ""},
		{1, `{\an1}`, " position:5%,line-left align:left"},
		{3, `{\an3}`, " position:95%,line-right align:right"},
		{5, `{\an5}`, " line:50%,center"},
		{7, `{\an7}`, " line:5% position:5%,line-left align:left"},
		{8, `{\an8}`, " line:5%"},
		{9, `{\an9}`, " line:5% position:95%,line-right align:right"},
		{12, "", ""}, // out of range: the default, never a broken tag
	} {
		if got := assAlign(tt.align); got != tt.ass {
			t.Errorf("assAlign(%d) = %q, want %q", tt.align, got, tt.ass)
		}
		if got := vttSettings(tt.align); got != tt.vtt {
			t.Errorf("vttSettings(%d) = %q, want %q", tt.align, got, tt.vtt)
		}
	}
}
