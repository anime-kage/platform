package handler

import (
	"testing"
	"time"

	"animekage/backend/internal/repo"
)

func TestCompanionMood(t *testing.T) {
	now := time.Date(2026, 10, 10, 15, 0, 0, 0, time.UTC)
	day := func(d int) *time.Time { x := time.Date(2026, 10, d, 9, 0, 0, 0, time.UTC); return &x }
	old := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name string
		rows []repo.CompanionRow
		want string
	}{
		{"fed today", []repo.CompanionRow{{Active: true, FedOn: day(10), HatchedAt: old}}, "fericit"},
		{"petted yesterday", []repo.CompanionRow{{Active: true, PettedOn: day(9), HatchedAt: old}}, "fericit"},
		{"two days", []repo.CompanionRow{{Active: true, FedOn: day(8), HatchedAt: old}}, "bine"},
		{"three days", []repo.CompanionRow{{Active: true, FedOn: day(7), PettedOn: day(6), HatchedAt: old}}, "trist"},
		{"just hatched", []repo.CompanionRow{{Active: true, HatchedAt: time.Date(2026, 10, 10, 8, 0, 0, 0, time.UTC)}}, "fericit"},
		{"never cared for", []repo.CompanionRow{{Active: true, HatchedAt: old}}, "trist"},
		// care given to the one active before still counts after switching
		{"cared for another today", []repo.CompanionRow{{Active: true, HatchedAt: old}, {FedOn: day(10), HatchedAt: old}}, "fericit"},
	} {
		m := careOf(tt.rows, now)
		if got := companionMood(true, m, now); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
	if got := companionMood(false, careOf(nil, now), now); got != "odihna" {
		t.Errorf("an inactive companion should rest, got %s", got)
	}
	m := careOf([]repo.CompanionRow{{Active: true, HatchedAt: old}, {FedOn: day(10), HatchedAt: old}}, now)
	if !m.fedToday || m.pettedToday {
		t.Errorf("fed today on any companion counts for the member: %+v", m)
	}
}
