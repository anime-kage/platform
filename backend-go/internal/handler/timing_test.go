package handler

import "testing"

func TestCheckTiming(t *testing.T) {
	for _, c := range []struct {
		start, end int
		ok         bool
	}{
		{0, 1500, true},
		{61000, 63500, true},
		{-1, 1000, false},          // before the episode starts
		{5000, 5000, false},        // ends when it starts
		{5000, 4000, false},        // ends before it starts
		{0, maxEventMs + 1, false}, // longer than any episode
	} {
		if got := checkTiming(c.start, c.end) == ""; got != c.ok {
			t.Errorf("checkTiming(%d, %d) ok=%v, want %v", c.start, c.end, got, c.ok)
		}
	}
}
