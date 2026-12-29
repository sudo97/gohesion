package core

type Entry struct {
	Id   int
	Decl string
	Line int
	Col  int
	Deps []int
}

type Islands [][]Entry

// Cohesion returns the probability that two randomly picked entries
// belong to the same island.
//
// Formula: sum((size(island)/size(total))^2)
//
// Properties:
//   - 1.0 when all entries are in one island
//   - lower values when entries are spread across many similarly-sized islands
//   - for the same number of islands, larger islands increase cohesion
func (islands Islands) Cohesion() float64 {
	total := 0
	for _, group := range islands {
		total += len(group)
	}

	if total == 0 {
		return 1
	}

	cohesion := 0.0
	for _, group := range islands {
		p := float64(len(group)) / float64(total)
		cohesion += p * p
	}

	return cohesion
}

// NormalizedCohesion rescales Cohesion from [1/n, 1] to [0, 1], where n is the
// total number of entries, so that modules of different sizes can be compared.
//
// Formula: (C - 1/n) / (1 - 1/n)
//
// It is 0 when every entry is isolated and 1 when all entries share one island.
// The formula is undefined for n < 2; ok is false for these trivial inputs and
// they have no normalized score.
//
// The computation uses the equivalent integer form
// (sum(size(island)^2) - n) / (n^2 - n), which hits both bounds exactly.
func (islands Islands) NormalizedCohesion() (score float64, ok bool) {
	total := 0
	sumOfSquares := 0
	for _, group := range islands {
		total += len(group)
		sumOfSquares += len(group) * len(group)
	}

	if total < 2 {
		return 0, false
	}

	return float64(sumOfSquares-total) / float64(total*total-total), true
}

func (e1 *Entry) Equal(e2 *Entry) bool {
	if e1.Id != e2.Id || e1.Col != e2.Col || e1.Decl != e2.Decl || e1.Line != e2.Line {
		return false
	}
	if len(e1.Deps) != len(e2.Deps) {
		return false
	}

	for i, d := range e1.Deps {
		if d != e2.Deps[i] {
			return false
		}
	}

	return true
}
