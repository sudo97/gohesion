package core

import (
	"math"
	"testing"
)

// islandsOfSizes builds islands holding the given number of entries each.
func islandsOfSizes(sizes ...int) Islands {
	islands := make(Islands, 0, len(sizes))
	id := 0
	for _, size := range sizes {
		group := make([]Entry, 0, size)
		for i := 0; i < size; i++ {
			id++
			group = append(group, Entry{Id: id})
		}
		islands = append(islands, group)
	}
	return islands
}

func isolatedNodes(n int) Islands {
	sizes := make([]int, n)
	for i := range sizes {
		sizes[i] = 1
	}
	return islandsOfSizes(sizes...)
}

func TestNormalizedCohesion(t *testing.T) {
	cases := []struct {
		name           string
		islands        Islands
		wantCohesion   float64
		wantNormalized float64
	}{
		{"single island", islandsOfSizes(7), 1, 1},
		{"smallest single island", islandsOfSizes(2), 1, 1},
		{"n=5, islands 2+3", islandsOfSizes(2, 3), 0.52, 0.4},
		{"n=10, islands 9+1", islandsOfSizes(9, 1), 0.82, 0.8},
		{"n=10, islands 5+5", islandsOfSizes(5, 5), 0.5, 4.0 / 9.0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.islands.Cohesion(); math.Abs(got-tc.wantCohesion) > 1e-9 {
				t.Errorf("cohesion: want %v, got %v", tc.wantCohesion, got)
			}
			got, ok := tc.islands.NormalizedCohesion()
			if !ok {
				t.Fatalf("expected a normalized score, got trivial")
			}
			if math.Abs(got-tc.wantNormalized) > 1e-9 {
				t.Errorf("normalized cohesion: want %v, got %v", tc.wantNormalized, got)
			}
		})
	}
}

// The lower bound must be exactly 0 for every size: a rounding residue such as
// -1e-17 would leave the documented range and print as "-0.0000".
func TestNormalizedCohesion_IsolatedNodesAreExactlyZero(t *testing.T) {
	for n := 2; n <= 200; n++ {
		islands := isolatedNodes(n)
		if got, want := islands.Cohesion(), 1/float64(n); math.Abs(got-want) > 1e-9 {
			t.Fatalf("n=%d: cohesion: want %v, got %v", n, want, got)
		}
		got, ok := islands.NormalizedCohesion()
		if !ok {
			t.Fatalf("n=%d: expected a normalized score, got trivial", n)
		}
		if got != 0 || math.Signbit(got) {
			t.Fatalf("n=%d: normalized cohesion: want exactly 0, got %v", n, got)
		}
	}
}

func TestNormalizedCohesion_TrivialModulesHaveNoScore(t *testing.T) {
	for n := 0; n <= 1; n++ {
		islands := isolatedNodes(n)
		if got, ok := islands.NormalizedCohesion(); ok {
			t.Errorf("n=%d: expected trivial, got score %v", n, got)
		}
		if got := islands.Cohesion(); got != 1 {
			t.Errorf("n=%d: raw cohesion must stay 1, got %v", n, got)
		}
	}
}
