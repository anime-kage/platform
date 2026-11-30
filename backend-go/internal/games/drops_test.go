package games

import (
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
}

// The promise: never a day without a card, and never more than the guaranteed
// one plus DropMaxExtra.
func TestDropScheduleAlwaysOneNeverTooMany(t *testing.T) {
	counts := map[int]int{}
	for i := 0; i < 400; i++ {
		d := day(2026, time.January, 1).AddDate(0, 0, i)
		s := DropSchedule(d)
		if len(s) < 1 {
			t.Fatalf("%s: no card scheduled at all", d.Format("2006-01-02"))
		}
		if len(s) > 1+DropMaxExtra {
			t.Fatalf("%s: %d cards, max is %d", d.Format("2006-01-02"), len(s), 1+DropMaxExtra)
		}
		counts[len(s)]++
	}
	// A day of exactly one must actually occur, or "or even none of them drops"
	// is not true of the extras.
	if counts[1] == 0 {
		t.Errorf("no day in 400 had just the guaranteed card: %v", counts)
	}
	// And the spread should reach beyond one, or the extras never happen.
	if len(counts) < 3 {
		t.Errorf("card counts barely vary across 400 days: %v", counts)
	}
}

func TestDropScheduleRespectsWindowAndGap(t *testing.T) {
	for i := 0; i < 400; i++ {
		d := day(2026, time.March, 1).AddDate(0, 0, i)
		s := DropSchedule(d)
		for n, at := range s {
			if h := at.UTC().Hour(); h < dropStartUTC || h >= dropEndUTC {
				t.Fatalf("%s card %d at %s, outside %02d:00-%02d:00 UTC",
					d.Format("2006-01-02"), n, at.Format("15:04"), dropStartUTC, dropEndUTC)
			}
			if n > 0 {
				if gap := at.Sub(s[n-1]); gap < DropMinGap {
					t.Fatalf("%s cards %d and %d are %s apart, minimum is %s",
						d.Format("2006-01-02"), n-1, n, gap, DropMinGap)
				}
			}
		}
		if !WithinDropHours(s[0]) {
			t.Fatalf("%s: first card outside drop hours", d.Format("2006-01-02"))
		}
	}
}

// Seeding from the date, not the clock. The bot rebuilds the schedule on every
// tick and after every restart; if it re-rolled, a time the day had already
// passed could fire a second card, or move into the future and skip one.
func TestDropScheduleIsStableForTheSameDay(t *testing.T) {
	d := day(2026, time.July, 4)
	first := DropSchedule(d)
	for i := 0; i < 20; i++ {
		// Same calendar day, different clock — as a restart would see it.
		again := DropSchedule(d.Add(time.Duration(i) * 17 * time.Minute))
		if len(again) != len(first) {
			t.Fatalf("re-read gave %d cards, first read gave %d", len(again), len(first))
		}
		for n := range first {
			if !again[n].Equal(first[n]) {
				t.Fatalf("card %d moved from %s to %s on re-read",
					n, first[n].Format("15:04"), again[n].Format("15:04"))
			}
		}
	}
}

// The original complaint: the first card came at 07:0x every single day. Six
// consecutive days of real data were 07:01, 07:01, 07:01, 07:01, 07:08, 07:03.
func TestFirstCardTimeIsNotAlwaysTheWindowStart(t *testing.T) {
	seen := map[int]int{}
	atStart := 0
	for i := 0; i < 200; i++ {
		s := DropSchedule(day(2026, time.May, 1).AddDate(0, 0, i))
		h := s[0].UTC().Hour()
		seen[h]++
		if h == dropStartUTC {
			atStart++
		}
	}
	if len(seen) < 8 {
		t.Errorf("first card lands in only %d distinct hours across 200 days: %v", len(seen), seen)
	}
	// One hour in a 14-hour window is ~7%; anything near "always" is the bug.
	if atStart > 40 {
		t.Errorf("first card was at %02d:00 on %d of 200 days", dropStartUTC, atStart)
	}
}

// The other complaint: claiming a card made the next one appear minutes later,
// because the old check only asked whether the day was far enough along. With a
// schedule, the next card is due at its own time regardless of when the
// previous was claimed.
func TestClaimingDoesNotUnlockTheNextCardImmediately(t *testing.T) {
	d := day(2026, time.August, 20)
	s := DropSchedule(d)
	if len(s) < 2 {
		// Find a day that actually has an extra to test against.
		for i := 1; i < 60 && len(s) < 2; i++ {
			d = day(2026, time.August, 20).AddDate(0, 0, i)
			s = DropSchedule(d)
		}
	}
	if len(s) < 2 {
		t.Skip("no multi-card day found to test spacing against")
	}
	// One card has gone out. A moment later, the second must not be due.
	justAfter := s[0].Add(time.Minute)
	if DropDue(justAfter, 1) {
		t.Errorf("second card due %s, only a minute after the first at %s",
			justAfter.Format("15:04"), s[0].Format("15:04"))
	}
	// It becomes due at its own scheduled time.
	if !DropDue(s[1], 1) {
		t.Errorf("second card not due at its scheduled %s", s[1].Format("15:04"))
	}
}

func TestDropDueBounds(t *testing.T) {
	d := day(2026, time.February, 10)
	s := DropSchedule(d)
	// Before the first scheduled time nothing is due.
	if DropDue(s[0].Add(-time.Minute), 0) {
		t.Error("a card was due before its scheduled time")
	}
	if !DropDue(s[0], 0) {
		t.Error("the first card was not due at its scheduled time")
	}
	// Past the day's quota, nothing more.
	end := time.Date(d.Year(), d.Month(), d.Day(), dropEndUTC-1, 59, 0, 0, time.UTC)
	if DropDue(end, len(s)) {
		t.Errorf("a %dth card was due on a day scheduled for %d", len(s)+1, len(s))
	}
	if DropDue(end, -1) {
		t.Error("a negative count was treated as due")
	}
}
