package games

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCompanionCatalogue(t *testing.T) {
	// Gens 1 to 3 are 386 species; the 9 babies before an earlier form are left out
	if len(companionSpecies) != 377 {
		t.Fatalf("%d species, want 377", len(companionSpecies))
	}
	for _, baby := range []int{172, 173, 174, 236, 238, 239, 240, 298, 360} {
		if _, ok := companionSpecies[baby]; ok {
			t.Errorf("baby %d should be left out", baby)
		}
	}
	seen := map[int]bool{}
	for _, l := range companionLines {
		if CompanionLineRarity(l.Base) == "" || companionSpecies[l.Base].From != 0 {
			t.Errorf("line %d does not start at a first form", l.Base)
		}
		for _, m := range CompanionLineMembers(l.Base) {
			if seen[m] {
				t.Errorf("species %d is in two lines", m)
			}
			seen[m] = true
		}
	}
	if len(seen) != len(companionSpecies) {
		t.Fatalf("lines cover %d species, want every one", len(seen))
	}
}

func TestEvolution(t *testing.T) {
	// Charmander -> Charmeleon -> Charizard
	if got := CompanionLineMembers(4); !slices.Equal(got, []int{4, 5, 6}) {
		t.Fatalf("charmander line = %v", got)
	}
	if CompanionStage(6) != 3 || CompanionLineOf(6) != 4 {
		t.Fatalf("charizard stage %d line %d", CompanionStage(6), CompanionLineOf(6))
	}
	if got := CompanionPath(6); !slices.Equal(got, []int{4, 5, 6}) {
		t.Fatalf("path to charizard = %v", got)
	}
	// not enough care yet, then the second form, then the third at 20
	if CompanionCanEvolve(4, 6) != nil {
		t.Fatal("charmander evolved before 7 care")
	}
	if got := CompanionCanEvolve(4, 7); !slices.Equal(got, []int{5}) {
		t.Fatalf("charmander at 7 care -> %v", got)
	}
	if CompanionCanEvolve(5, 19) != nil || !slices.Equal(CompanionCanEvolve(5, 20), []int{6}) {
		t.Fatal("charmeleon should need 20 care")
	}
	if CompanionCanEvolve(6, 100) != nil {
		t.Fatal("charizard has nothing to evolve into")
	}
	// Eevee branches into the three Gen 1 forms and the two of Gen 2
	if got := CompanionCanEvolve(133, 7); !slices.Equal(got, []int{134, 135, 136, 196, 197}) {
		t.Fatalf("eevee -> %v", got)
	}
	// a Gen 2 evolution joins the Gen 1 line, which stays in Gen 1
	if got := CompanionEvolvesTo(42); !slices.Equal(got, []int{169}) || CompanionLineOf(169) != 41 || CompanionGen(CompanionLineOf(169)) != 1 {
		t.Fatalf("golbat -> %v", got)
	}
	// Gen 3 lines start in Gen 3, and Azurill is left out: Marill still starts
	// its line in Gen 2
	if CompanionGen(CompanionLineOf(260)) != 3 || CompanionLineOf(184) != 183 || CompanionGen(183) != 2 {
		t.Fatal("swampert should be Gen 3, azumarill's line should start at Marill (Gen 2)")
	}
	// Tyrogue is left out, so Hitmontop is a Gen 2 line of its own
	if CompanionLineOf(237) != 237 || CompanionGen(237) != 2 {
		t.Fatal("hitmontop should be its own Gen 2 line")
	}
	// a later-generation baby is skipped: Pikachu starts its line
	if CompanionLineOf(26) != 25 || companionSpecies[25].From != 0 {
		t.Fatal("pikachu should start its line")
	}
}

func TestRollEggOdds(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	got := map[string]int{}
	const n = 100000
	for i := 0; i < n; i++ {
		got[RollEgg(r.IntN).Rarity]++
	}
	for _, w := range RarityWeight {
		share := float64(got[w.Tier]) * 100 / n
		if share < float64(w.Weight)-1 || share > float64(w.Weight)+1 {
			t.Errorf("%s came up %.1f%% of the time, want about %d%%", w.Tier, share, w.Weight)
		}
	}
}
