package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdentityRecordValidation(t *testing.T) {
	const id = "0f7c1d1d-2a89-4268-a80a-279e0e5d68fb"
	const fields = `"schema_version":1,"repository_id":"` + id + `"`
	path := filepath.Join(t.TempDir(), "repository.json")
	for _, test := range []struct {
		body  string
		valid bool
	}{
		{"{" + fields + "}", true},
		{"{" + fields + `,"schema_version":1}`, false},
		{"{" + fields + `,"extra":{"k":1,"k":2}}`, false},
		{"{" + fields + "} {}", false},
		{`{"schema_version":1,"repository_id":"bad"}`, false},
		{`{"schema_version":1.0,"repository_id":"` + id + `"}`, false},
	} {
		if err := os.WriteFile(path, []byte(test.body), 0600); err != nil {
			t.Fatal(err)
		}
		record, err := attempt(func() map[string]any { return readRecord(path, "repository_id") })
		if test.valid {
			if err != nil || record["repository_id"] != id {
				t.Errorf("valid record: %v, %v", record, err)
			}
		} else if problem, ok := err.(failure); !ok || problem.code != "conflict" {
			t.Errorf("expected conflict for %s, got %v", test.body, err)
		}
	}
}
