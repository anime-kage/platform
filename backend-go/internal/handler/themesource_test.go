package handler

import (
	"context"
	"testing"
	"time"
)

func withThemeSource(t *testing.T, s *sourceHealth) {
	t.Helper()
	old := themeSource
	themeSource = s
	t.Cleanup(func() { themeSource = old })
}

// A request never waits on the probe: the first answer is the old one, and the
// result of the check shows up on a later request.
func TestSourceHealthChecksInBackground(t *testing.T) {
	calls := make(chan struct{}, 4)
	s := &sourceHealth{ok: true, probe: func(context.Context, string) bool {
		calls <- struct{}{}
		return false
	}}
	if !s.primaryOK("https://a.example/x.ogg") {
		t.Fatal("first answer should be the previous state, not the probe's")
	}
	select {
	case <-calls:
	case <-time.After(time.Second):
		t.Fatal("probe never ran")
	}
	deadline := time.Now().Add(time.Second)
	for s.primaryOK("https://a.example/x.ogg") {
		if time.Now().After(deadline) {
			t.Fatal("down result never took effect")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(calls) != 0 {
		t.Fatal("probed again inside the check interval")
	}
}

func TestThemeSourcesBackupFirstWhenPrimaryDown(t *testing.T) {
	withThemeSource(t, &sourceHealth{ok: false, checked: time.Now()})
	a, aa, v, va := themeSources("at.ogg", "amq.mp3", "at.webm", "amq.webm")
	if a != "amq.mp3" || aa != "at.ogg" || v != "amq.webm" || va != "at.webm" {
		t.Fatalf("got %s %s %s %s", a, aa, v, va)
	}
}

func TestThemeSourcesUnchangedWhenPrimaryUp(t *testing.T) {
	withThemeSource(t, &sourceHealth{ok: true, checked: time.Now()})
	a, aa, v, va := themeSources("at.ogg", "amq.mp3", "at.webm", "amq.webm")
	if a != "at.ogg" || aa != "amq.mp3" || v != "at.webm" || va != "amq.webm" {
		t.Fatalf("got %s %s %s %s", a, aa, v, va)
	}
}

// A song with no backup keeps its only source whatever the check says.
func TestThemeSourcesNoBackupKeepsPrimary(t *testing.T) {
	withThemeSource(t, &sourceHealth{ok: false, checked: time.Now()})
	if a, aa, _, _ := themeSources("at.ogg", "", "at.webm", ""); a != "at.ogg" || aa != "" {
		t.Fatalf("got %s %s", a, aa)
	}
}
