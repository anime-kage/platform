package games

import "testing"

// A fresh run pays the flat rate.
func TestHiloPaysBeforeTheCap(t *testing.T) {
	xp, gold := HiloAward(0, 0)
	if gold != HiloGoldPerCorrect || xp != HiloXPPerCorrect {
		t.Errorf("got %d xp / %d gold, want %d / %d", xp, gold, HiloXPPerCorrect, HiloGoldPerCorrect)
	}
}

// The cap is the whole point: an endless mode that keeps paying becomes the
// best-earning thing on the site and every daily stops being worth opening.
func TestHiloStopsPayingAtTheCap(t *testing.T) {
	if _, gold := HiloAward(HiloDailyGoldCap, 0); gold != 0 {
		t.Errorf("at the gold cap the award should be 0, got %d", gold)
	}
	if xp, _ := HiloAward(0, HiloDailyXPCap); xp != 0 {
		t.Errorf("at the xp cap the award should be 0, got %d", xp)
	}
}

// The last award must not overshoot: a player one gold short of the cap gets
// one gold, not the full rate.
func TestHiloTrimsTheFinalAward(t *testing.T) {
	_, gold := HiloAward(HiloDailyGoldCap-1, 0)
	if gold != 1 {
		t.Errorf("got %d, want exactly 1 to land on the cap", gold)
	}
	xp, _ := HiloAward(0, HiloDailyXPCap-2)
	if xp != 2 {
		t.Errorf("got %d xp, want exactly 2", xp)
	}
}

// Gold and xp cap independently, so hitting one must not silently stop the
// other.
func TestHiloCapsAreIndependent(t *testing.T) {
	xp, gold := HiloAward(HiloDailyGoldCap, 0)
	if gold != 0 {
		t.Errorf("gold should be capped, got %d", gold)
	}
	if xp == 0 {
		t.Error("xp should still pay when only gold is capped")
	}
}

// Totals can never exceed the ceiling however many rounds are played.
func TestHiloNeverExceedsTheCap(t *testing.T) {
	g, x := 0, 0
	for i := 0; i < 500; i++ {
		xp, gold := HiloAward(g, x)
		g += gold
		x += xp
	}
	if g != HiloDailyGoldCap {
		t.Errorf("gold settled at %d, want exactly %d", g, HiloDailyGoldCap)
	}
	if x != HiloDailyXPCap {
		t.Errorf("xp settled at %d, want exactly %d", x, HiloDailyXPCap)
	}
}
