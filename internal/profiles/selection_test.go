package profiles

import (
	"github.com/nayaccr/nyasub/internal/source/normalize"
	"testing"
)

func TestSelectionIntersectsSourcesWithExactGroups(t *testing.T) {
	nodes := []normalize.Node{
		{Name: "one", SourceID: "a", Tags: []string{"group=JP"}},
		{Name: "two", SourceID: "b", Tags: []string{"group=JP"}},
		{Name: "three", SourceID: "a", Tags: []string{"group=JPN"}},
	}
	got := (Selection{SourceIDs: []string{"a"}, Groups: []string{"JP"}}).Apply(nodes)
	if len(got) != 1 || got[0].Name != "one" {
		t.Fatalf("unexpected selection: %+v", got)
	}
	if len((Selection{}).Apply(nodes)) != 3 {
		t.Fatal("empty selection must preserve authorized nodes")
	}
	if len((Selection{Groups: []string{"absent"}}).Apply(nodes)) != 0 {
		t.Fatal("missing group must not fall back to all nodes")
	}
}
