package handler

import (
	"testing"
	"time"
)

func TestResolveGuard(t *testing.T) {
	var g resolveGuard
	now := time.Now()
	if !g.allow("vtbe", 1, now) {
		t.Fatal("a fresh host must be tried")
	}
	// a dead source is skipped for hours, the host is not yet
	g.report("vtbe", 1, false, now)
	if g.allow("vtbe", 1, now.Add(time.Hour)) {
		t.Fatal("a failed source should be skipped")
	}
	if !g.allow("vtbe", 2, now) {
		t.Fatal("one failure must not close the host")
	}
	// three in a row: the host is skipped
	g.report("vtbe", 2, false, now)
	g.report("vtbe", 3, false, now)
	if g.allow("vtbe", 4, now.Add(10*time.Minute)) {
		t.Fatal("a failing host should be skipped")
	}
	if !g.allow("other", 9, now) {
		t.Fatal("another host is unaffected")
	}
	// after the hold, exactly one trial goes through
	later := now.Add(guardOpenFor + time.Minute)
	if !g.allow("vtbe", 5, later) {
		t.Fatal("a trial should be let through after the hold")
	}
	if g.allow("vtbe", 6, later) {
		t.Fatal("only one trial at a time")
	}
	// the viewer left during the trial: the next view may try
	g.abandon("vtbe")
	if !g.allow("vtbe", 6, later) {
		t.Fatal("an abandoned trial must free the host for the next one")
	}
	// the trial fails: held again
	g.report("vtbe", 5, false, later)
	if g.allow("vtbe", 7, later.Add(time.Minute)) {
		t.Fatal("a failed trial holds the host again")
	}
	// next trial succeeds: open for everyone
	later2 := later.Add(guardOpenFor + time.Minute)
	if !g.allow("vtbe", 8, later2) {
		t.Fatal("second trial")
	}
	g.report("vtbe", 8, true, later2)
	if !g.allow("vtbe", 10, later2) || !g.allow("vtbe", 11, later2) {
		t.Fatal("a host that answered is open again")
	}
}
