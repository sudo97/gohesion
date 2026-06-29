package main

import (
	"testing"
)

func TestIslandsEmpty(t *testing.T) {
	res := GroupIslands([]Entry{})
	if len(res) > 0 {
		t.Errorf("Should produce empty output")
	}
}

func TestIslandsSingleItem(t *testing.T) {
	res := GroupIslands([]Entry{{Id: 1, Decl: "type T", Line: 1, Col: 1}})
	expectedRes := [][]Entry{{{Id: 1, Decl: "type T", Line: 1, Col: 1}}}

	if len(expectedRes) != len(res) {
		t.Errorf("Groups is wrong len, want %d, got %d", len(expectedRes), len(res))
	}

	for i, group := range res {
		expectedGroup := expectedRes[i]

		if len(expectedGroup) != len(group) {
			t.Errorf("Group %d is wrong, want len %d, gut %d", i, len(expectedGroup), len(group))
		}

		for j, entry := range group {
			expectedEntry := expectedGroup[j]
			if !expectedEntry.Equal(&entry) {
				t.Errorf("Entries are not equal at [%d, %d], want %+v, got %+v", i, j, expectedEntry, entry)
			}
		}
	}
}

func TestIslandsTwoItems(t *testing.T) {
	entries := []Entry{{Id: 1, Decl: "type T1", Line: 1, Col: 1}, {Id: 2, Decl: "type T2", Line: 2, Col: 1, Deps: []int{1}}}
	res := GroupIslands(entries)
	expectedRes := [][]Entry{{
		{Id: 1, Decl: "type T1", Line: 1, Col: 1},
		{Id: 2, Decl: "type T2", Line: 2, Col: 1, Deps: []int{1}},
	}}

	if len(expectedRes) != len(res) {
		t.Errorf("Groups is wrong len, want %d, got %d", len(expectedRes), len(res))
	}

	for i, group := range res {
		expectedGroup := expectedRes[i]

		if len(expectedGroup) != len(group) {
			t.Errorf("Group %d is wrong, want len %d, got %d", i, len(expectedGroup), len(group))
		}

		for j, entry := range group {
			expectedEntry := expectedGroup[j]
			if !expectedEntry.Equal(&entry) {
				t.Errorf("Entries are not equal at [%d, %d], want %+v, got %+v", i, j, expectedEntry, entry)
			}
		}
	}
}

func TestEntryEqualDepsDifferentContent(t *testing.T) {
	e1 := Entry{Id: 1, Decl: "type T", Line: 1, Col: 1, Deps: []int{1, 2}}
	e2 := Entry{Id: 1, Decl: "type T", Line: 1, Col: 1, Deps: []int{1, 3}}

	if e1.Equal(&e2) {
		t.Errorf("entries with different deps values should not be equal")
	}
}
