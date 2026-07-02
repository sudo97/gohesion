package core

import (
	"math"
	"reflect"
	"sort"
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

func TestEntryEqualHappyPathAndFieldMismatches(t *testing.T) {
	base := Entry{Id: 10, Decl: "const A", Line: 2, Col: 3, Deps: []int{1, 2}}
	identical := Entry{Id: 10, Decl: "const A", Line: 2, Col: 3, Deps: []int{1, 2}}
	if !base.Equal(&identical) {
		t.Fatalf("expected identical entries to be equal")
	}

	cases := []struct {
		name  string
		other Entry
	}{
		{name: "different id", other: Entry{Id: 11, Decl: "const A", Line: 2, Col: 3, Deps: []int{1, 2}}},
		{name: "different decl", other: Entry{Id: 10, Decl: "const B", Line: 2, Col: 3, Deps: []int{1, 2}}},
		{name: "different line", other: Entry{Id: 10, Decl: "const A", Line: 4, Col: 3, Deps: []int{1, 2}}},
		{name: "different col", other: Entry{Id: 10, Decl: "const A", Line: 2, Col: 4, Deps: []int{1, 2}}},
		{name: "different deps length", other: Entry{Id: 10, Decl: "const A", Line: 2, Col: 3, Deps: []int{1}}},
	}

	for _, tc := range cases {
		if base.Equal(&tc.other) {
			t.Fatalf("expected entries to differ for case %q", tc.name)
		}
	}
}

func TestIslandsCohesionForTwoAndThreeSplit(t *testing.T) {
	islands := Islands{
		{{Id: 1}, {Id: 2}},
		{{Id: 3}, {Id: 4}, {Id: 5}},
	}

	want := 13.0 / 25.0 // (2/5)^2 + (3/5)^2
	got := islands.Cohesion()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("cohesion mismatch: want %f, got %f", want, got)
	}

	if got <= 0 || got >= 1 {
		t.Fatalf("cohesion for a split graph should be in (0,1), got %f", got)
	}
}

func TestGroupIslandsUnionBranchesAndEdgeCases(t *testing.T) {
	entries := []Entry{
		{Id: 1, Decl: "n1", Deps: nil},
		{Id: 2, Decl: "n2", Deps: []int{1, 7}}, // equal-rank union then rankA>rankB branch
		{Id: 3, Decl: "n3", Deps: nil},
		{Id: 4, Decl: "n4", Deps: []int{3}},
		{Id: 5, Decl: "n5", Deps: []int{1, 2, 999}}, // rankA<rankB branch, same-root branch, unknown dep ignored
		{Id: 6, Decl: "n6", Deps: nil},
		{Id: 7, Decl: "n7", Deps: nil},
	}

	groups := GroupIslands(entries)
	if len(groups) != 3 {
		t.Fatalf("expected 3 groups, got %d (%#v)", len(groups), groups)
	}

	actual := sortedGroupIDSets(groups)
	want := [][]int{{1, 2, 5, 7}, {3, 4}, {6}}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("group partition mismatch\nwant: %#v\ngot:  %#v", want, actual)
	}
}

func sortedGroupIDSets(groups [][]Entry) [][]int {
	out := make([][]int, 0, len(groups))
	for _, group := range groups {
		ids := make([]int, 0, len(group))
		for _, entry := range group {
			ids = append(ids, entry.Id)
		}
		sort.Ints(ids)
		out = append(out, ids)
	}
	return out
}
