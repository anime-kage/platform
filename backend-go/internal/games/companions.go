package games

// Companions: Pokémon from Gens 1 to 3 that a member hatches from a mystery egg
// bought with gold, looks after, and evolves.
//
// An egg hatches the first form of a random line, by rarity tier. Care (one
// feed and one pet a day, per member, given to the active companion) earns
// points; at EvolveAt[n] points the next form is
// ready and the member chooses to evolve, picking the branch where there is one
// (Eevee). Every form reached stays unlocked, so a member can keep showing an
// earlier one while the companion grows. The species table and lines are in
// companions_data.go.

import "sort"

// CompanionSpecies is one Pokémon. From is the form it evolves from, 0 for the
// first form of a line.
type CompanionSpecies struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	From int    `json:"-"`
}

// CompanionLine is what an egg can hatch: a line, named by its first form.
type CompanionLine struct {
	Base   int    `json:"base"`
	Rarity string `json:"rarity"`
}

const (
	EggPrice        = 500 // gold
	DuplicateRefund = 200 // gold back for a line the member already has
)

// RarityWeight is the chance of each tier, out of 100. The tier is drawn first
// and then a line within it, so a tier's odds do not depend on how many lines
// it holds.
var RarityWeight = []struct {
	Tier   string `json:"tier"`
	Weight int    `json:"weight"`
}{{"comun", 60}, {"rar", 25}, {"epic", 12}, {"legendar", 3}}

// EvolveAt is the total care needed to reach each stage: the second form at 7,
// the third at 20. One feed and one pet a day is 2 points.
var EvolveAt = map[int]int{2: 7, 3: 20}

// CompanionByID finds a species.
func CompanionByID(id int) (CompanionSpecies, bool) {
	s, ok := companionSpecies[id]
	return s, ok
}

// CompanionGen is the generation a species was introduced in. A line belongs to
// the generation of its first form, so Zubat's line stays in Gen 1 even though
// it now reaches Crobat. One egg hatches any generation.
func CompanionGen(id int) int {
	switch {
	case id <= 151:
		return 1
	case id <= 251:
		return 2
	default:
		return 3
	}
}

// CompanionLines is every line an egg can hatch.
func CompanionLines() []CompanionLine { return companionLines }

// CompanionLineOf is the line a species belongs to, by its first form.
func CompanionLineOf(id int) int {
	for {
		s, ok := companionSpecies[id]
		if !ok || s.From == 0 {
			return id
		}
		id = s.From
	}
}

// CompanionLineRarity is the tier of a line, "" when there is no such line.
func CompanionLineRarity(base int) string {
	for _, l := range companionLines {
		if l.Base == base {
			return l.Rarity
		}
	}
	return ""
}

// CompanionStage is 1 for the first form of a line, 2 for its evolution, and so on.
func CompanionStage(id int) int {
	n := 1
	for s, ok := companionSpecies[id]; ok && s.From != 0; s, ok = companionSpecies[s.From] {
		n++
	}
	return n
}

// CompanionEvolvesTo lists the forms a species can evolve into, more than one where the
// line branches (Eevee).
func CompanionEvolvesTo(id int) []int {
	out := []int{}
	for _, s := range companionSpecies {
		if s.From == id {
			out = append(out, s.ID)
		}
	}
	sort.Ints(out)
	return out
}

// CompanionLineMembers is every species of a line, in evolution order.
func CompanionLineMembers(base int) []int {
	out := []int{base}
	for i := 0; i < len(out); i++ {
		out = append(out, CompanionEvolvesTo(out[i])...)
	}
	return out
}

// CompanionPath is the forms from the first of the line up to id: what a companion
// that has reached id has unlocked.
func CompanionPath(id int) []int {
	path := []int{}
	for s, ok := companionSpecies[id]; ok; s, ok = companionSpecies[s.From] {
		path = append([]int{s.ID}, path...)
		if s.From == 0 {
			break
		}
	}
	return path
}

// CompanionCanEvolve reports whether a companion at species id with this much care may
// evolve now, and into what.
func CompanionCanEvolve(id, care int) []int {
	next := CompanionEvolvesTo(id)
	if len(next) == 0 {
		return nil
	}
	if care < EvolveAt[CompanionStage(id)+1] {
		return nil
	}
	return next
}

// RollEgg draws a line: a tier by weight, then a line within it. intn is a
// random source like math/rand/v2's IntN, which is safe across requests; tests
// pass a seeded one.
func RollEgg(intn func(int) int) CompanionLine {
	total := 0
	for _, w := range RarityWeight {
		total += w.Weight
	}
	pick := intn(total)
	tier := RarityWeight[len(RarityWeight)-1].Tier
	for _, w := range RarityWeight {
		if pick < w.Weight {
			tier = w.Tier
			break
		}
		pick -= w.Weight
	}
	in := []CompanionLine{}
	for _, l := range companionLines {
		if l.Rarity == tier {
			in = append(in, l)
		}
	}
	return in[intn(len(in))]
}
