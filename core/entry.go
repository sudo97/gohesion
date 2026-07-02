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
