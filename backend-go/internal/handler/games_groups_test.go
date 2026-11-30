package handler

import (
	"encoding/json"
	"testing"
	"time"

	"animekage/backend/internal/games"
	"animekage/backend/internal/repo"
)

// A four-group board, three tiles each, matching games.GroupCount/GroupSize.
func groupsBoard(t *testing.T) *string {
	t.Helper()
	sets := []repo.GroupSet{
		{Label: "Mecha", Kind: "genre", Value: "Mecha", AnimeIDs: []int{1, 2, 3}},
		{Label: "Sunrise", Kind: "studio", Value: "Sunrise", AnimeIDs: []int{4, 5, 6}},
		{Label: "2006", Kind: "year", Value: "2006", AnimeIDs: []int{7, 8, 9}},
		{Label: "Isekai", Kind: "genre", Value: "Isekai", AnimeIDs: []int{10, 11, 12}},
	}
	b, err := json.Marshal(sets)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	return &s
}

func groupsRow(t *testing.T, submissions [][]int) *repo.PuzzleRow {
	t.Helper()
	g, err := json.Marshal(submissions)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(g)
	return &repo.PuzzleRow{
		ID: 1, Mode: games.ModeGroups,
		PlayDate: time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC),
		Groups:   groupsBoard(t), Guesses: &raw,
	}
}

// The bug this pins: a groups round ends on MaxGroupMistakes, not on a guess
// count. Four wrong submissions and nothing found is only four guesses, under
// MaxGuesses, so the generic test left Finished false and the week strip drew
// "·" for a lost day instead of "✕".
func TestGroupsLostRoundIsFinished(t *testing.T) {
	wrong := [][]int{{1, 2, 4}, {1, 2, 5}, {1, 2, 6}, {1, 2, 7}}
	if len(wrong) >= games.MaxGuesses {
		t.Fatalf("fixture must stay under MaxGuesses (%d) or it proves nothing",
			games.MaxGuesses)
	}
	v := toView(groupsRow(t, wrong), time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC))

	if v.Mistakes != games.MaxGroupMistakes {
		t.Fatalf("Mistakes = %d, want %d", v.Mistakes, games.MaxGroupMistakes)
	}
	if !v.Finished {
		t.Error("Finished = false after the mistake limit; the week strip needs it to draw ✕")
	}
	if v.Solved {
		t.Error("Solved = true on a lost round")
	}
	// Losing still reveals the board, so all four groups come back.
	if len(v.Found) != games.GroupCount {
		t.Errorf("Found = %d groups, want all %d revealed", len(v.Found), games.GroupCount)
	}
}

// A won round was never broken on the site: solving writes solved_at, and both
// Solved and Finished follow from that. This covers the same board WITHOUT
// solved_at, to pin that the view can tell a finished board from the guesses
// alone and does not depend on the timestamp agreeing with them.
func TestGroupsWonRoundIsFinishedFromGuessesAlone(t *testing.T) {
	all := [][]int{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}}
	v := toView(groupsRow(t, all), time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC))
	if v.Mistakes != 0 {
		t.Errorf("Mistakes = %d, want 0", v.Mistakes)
	}
	if !v.Finished {
		t.Error("Finished = false after finding every group")
	}
	if len(v.Found) != games.GroupCount {
		t.Errorf("Found = %d, want %d", len(v.Found), games.GroupCount)
	}
}

// A round still in progress must stay open, or the strip would mark today done
// and the board would reveal its answers early.
func TestGroupsRoundInProgressIsNotFinished(t *testing.T) {
	partial := [][]int{{1, 2, 3}, {4, 5, 7}}
	v := toView(groupsRow(t, partial), time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC))
	if v.Finished {
		t.Error("Finished = true with one group found and one mistake")
	}
	if v.Mistakes != 1 {
		t.Errorf("Mistakes = %d, want 1", v.Mistakes)
	}
	if len(v.Found) != 1 {
		t.Errorf("Found = %d, want only the solved group", len(v.Found))
	}
}

// The production winning path: solved_at is set, so Solved carries the ✓ the
// week strip draws. Here to document why only the losing case ever misbehaved.
func TestGroupsSolvedRoundMarksSolved(t *testing.T) {
	all := [][]int{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}}
	row := groupsRow(t, all)
	when := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	row.SolvedAt = &when

	v := toView(row, time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC))
	if !v.Solved {
		t.Error("Solved = false with solved_at set")
	}
	if !v.Finished {
		t.Error("Finished = false on a solved round")
	}
}
