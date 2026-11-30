package handler

import (
	"testing"
	"time"
)

func TestPresenceHub(t *testing.T) {
	var p presenceHub
	now := time.Now()
	five, nine := 5, 9
	ana := presenceEntry{UserID: 1, Username: "ana", Idx: &five}
	bob := presenceEntry{UserID: 2, Username: "bob", Idx: &nine, Editing: true}

	others, _, seq, _ := p.beat(7, ana, -1, now)
	if len(others) != 0 || seq != 0 {
		t.Fatalf("alone: others %v seq %d", others, seq)
	}
	others, _, _, _ = p.beat(7, bob, -1, now)
	if len(others) != 1 || others[0].Username != "ana" || *others[0].Idx != 5 {
		t.Fatalf("bob should see ana on line 5: %+v", others)
	}

	// bob saves line 9; ana's next beat carries it, bob's own does not
	text := "Salut!"
	p.note(7, lineChange{Idx: 9, RoText: &text, By: 2, ByName: "bob"})
	others, changes, seq2, reload := p.beat(7, ana, -1, now.Add(time.Second))
	if len(changes) != 0 || seq2 != 1 {
		t.Fatalf("a first beat (since -1) takes no changes, only the number: %v %d", changes, seq2)
	}
	// ana had counted from 0 (the room was quiet when she arrived)
	_, changes, _, reload = p.beat(7, ana, seq, now.Add(2*time.Second))
	if reload || len(changes) != 1 || *changes[0].RoText != "Salut!" || changes[0].ByName != "bob" {
		t.Fatalf("ana should get bob's line: %+v reload %v", changes, reload)
	}
	if _, changes, _, _ = p.beat(7, bob, seq, now.Add(2*time.Second)); len(changes) != 0 {
		t.Fatalf("bob must not get his own change back: %+v", changes)
	}
	_ = others

	// ana goes quiet: after the TTL bob no longer sees her
	others, _, _, _ = p.beat(7, bob, seq2, now.Add(presenceTTL+3*time.Second))
	if len(others) != 0 {
		t.Fatalf("ana should have timed out: %+v", others)
	}

	// a since older than what is kept asks for a full reload
	for i := 0; i < presenceChanges+5; i++ {
		p.note(7, lineChange{Idx: i, RoText: &text, By: 2})
	}
	if _, _, _, reload = p.beat(7, ana, 1, now.Add(20*time.Second)); !reload {
		t.Fatal("a stale since should ask for a reload")
	}
}
