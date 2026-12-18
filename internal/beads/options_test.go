package beads

import "testing"

func TestRoutingAndAuthorOverrides(t *testing.T) {
	const actor = "Test Operator"
	for _, args := range [][]string{
		{"ready", "--db=/elsewhere"}, {"show", "--repo", "other"},
		{"ready", "-qC/tmp"}, {"ready", "--global"}, {"ready", "--actor", actor},
		{"comments", "add", "id", "-aOther"}, {"comments", "add", "id", "--author=Other"},
	} {
		if validateOptions(args, actor) == nil {
			t.Errorf("accepted conflicting options %q", args)
		}
	}
	for _, args := range [][]string{
		{"comments", "add", "id", "--author", actor}, {"comments", "add", "id", "-a" + actor},
		{"update", "id", "--assignee", "Another operator"}, {"ready", "--json"},
	} {
		if err := validateOptions(args, actor); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
}
