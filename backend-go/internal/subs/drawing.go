package subs

import (
	"strconv"
	"strings"
)

// IsDrawing says whether a line's text is an ASS vector drawing rather than
// dialogue: "m 0 0 l 200 0 200 65 0 65" is a 200×65 rectangle a typesetter
// drew behind a sign. In the release's own subtitle file it renders as a shape
// ({\p1} mode); pulled out as plain text (the extraction goes through SRT,
// which keeps the coordinates and drops the {\p1} that marked them) it reads
// as a line of gibberish, gets "translated" as the same gibberish, and a
// hardsub would print it on screen. So: dropped at extraction, and skipped by
// every writer in case one is already stored.
//
// A drawing is only drawing commands (m n l b s p c) and numbers, starting
// with a move: no word of dialogue has that shape.
func IsDrawing(text string) bool {
	fields := strings.Fields(text)
	if len(fields) < 3 || !strings.EqualFold(fields[0], "m") {
		return false
	}
	for _, f := range fields {
		switch strings.ToLower(f) {
		case "m", "n", "l", "b", "s", "p", "c":
			continue
		}
		if _, err := strconv.ParseFloat(f, 64); err != nil {
			return false
		}
	}
	return true
}

// dropDrawings removes drawing lines from extracted events and numbers the
// rest again from 0, so the release's lines have no gaps.
func dropDrawings(events []Event) []Event {
	out := events[:0]
	for _, e := range events {
		if !IsDrawing(e.Text) {
			e.Idx = len(out)
			out = append(out, e)
		}
	}
	return out
}
