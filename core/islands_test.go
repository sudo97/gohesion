package core

import (
	"math"
	"testing"
)

func assertGroupsEqual(t *testing.T, expected [][]Entry, actual [][]Entry) {
	t.Helper()

	if len(expected) != len(actual) {
		t.Fatalf("Groups is wrong len, want %d, got %d", len(expected), len(actual))
	}

	for i, group := range actual {
		expectedGroup := expected[i]
		if len(expectedGroup) != len(group) {
			t.Fatalf("Group %d is wrong, want len %d, got %d", i, len(expectedGroup), len(group))
		}

		for j, entry := range group {
			expectedEntry := expectedGroup[j]
			if !expectedEntry.Equal(&entry) {
				t.Errorf("Entries are not equal at [%d, %d], want %+v, got %+v", i, j, expectedEntry, entry)
			}
		}
	}
}

func TestIslandsEmpty(t *testing.T) {
	res := GroupIslands([]Entry{})
	if len(res) > 0 {
		t.Errorf("Should produce empty output")
	}
	if res.Cohesion() != 1 {
		t.Errorf("empty islands cohesion should be 1, got %f", res.Cohesion())
	}
}

func TestIslandsSingleItem(t *testing.T) {
	res := GroupIslands([]Entry{{Id: 1, Decl: "type T", Line: 1, Col: 1}})
	expectedRes := [][]Entry{{{Id: 1, Decl: "type T", Line: 1, Col: 1}}}

	assertGroupsEqual(t, expectedRes, res)
	if res.Cohesion() != 1 {
		t.Errorf("single-item cohesion should be 1, got %f", res.Cohesion())
	}
}

func TestIslandsTwoItems(t *testing.T) {
	entries := []Entry{{Id: 1, Decl: "type T1", Line: 1, Col: 1}, {Id: 2, Decl: "type T2", Line: 2, Col: 1, Deps: []int{1}}}
	res := GroupIslands(entries)
	expectedRes := [][]Entry{{
		{Id: 1, Decl: "type T1", Line: 1, Col: 1},
		{Id: 2, Decl: "type T2", Line: 2, Col: 1, Deps: []int{1}},
	}}

	assertGroupsEqual(t, expectedRes, res)
	if res.Cohesion() != 1 {
		t.Errorf("single-island cohesion should be 1, got %f", res.Cohesion())
	}
}

func TestIslandsCohesionSizeAware(t *testing.T) {
	balanced := Islands{
		{{Id: 1}, {Id: 2}},
		{{Id: 3}, {Id: 4}},
	}
	// 2/4 and 2/4 => 0.25 + 0.25 = 0.5
	if math.Abs(balanced.Cohesion()-0.5) > 1e-9 {
		t.Errorf("balanced cohesion should be 0.5, got %f", balanced.Cohesion())
	}

	unbalanced := Islands{
		{{Id: 1}, {Id: 2}, {Id: 3}},
		{{Id: 4}},
	}
	// 3/4 and 1/4 => 0.5625 + 0.0625 = 0.625
	if math.Abs(unbalanced.Cohesion()-0.625) > 1e-9 {
		t.Errorf("unbalanced cohesion should be 0.625, got %f", unbalanced.Cohesion())
	}

	if unbalanced.Cohesion() <= balanced.Cohesion() {
		t.Errorf("expected unbalanced cohesion (%f) to be greater than balanced (%f)", unbalanced.Cohesion(), balanced.Cohesion())
	}
}

func TestEntryEqualDepsDifferentContent(t *testing.T) {
	e1 := Entry{Id: 1, Decl: "type T", Line: 1, Col: 1, Deps: []int{1, 2}}
	e2 := Entry{Id: 1, Decl: "type T", Line: 1, Col: 1, Deps: []int{1, 3}}

	if e1.Equal(&e2) {
		t.Errorf("entries with different deps values should not be equal")
	}
}
