package watcher

import (
	"slices"
	"testing"
)

func TestMatchRuleOrder(t *testing.T) {
	// The match rules run in order and the first to match wins: an explicit
	// date outranks a bare direction, which outranks a weekday resolved
	// against the publish date. The golden corpus pins the outcomes; this
	// pins the precedence and the rule names.
	want := []string{"explicit-date", "direction-only", "relative-date"}
	var got []string
	for _, r := range matchRules {
		if r.name == "" {
			t.Error("match rule with an empty name")
		}
		got = append(got, r.name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("match rule order = %v, want %v", got, want)
	}
}
