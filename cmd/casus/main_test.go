package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCommand(t *testing.T) {
	invoke := func(code int, status string, args ...string) report {
		t.Helper()
		var out bytes.Buffer
		if got := run(args, &out, io.Discard); got != code {
			t.Fatalf("want exit %d, got %d: %s", code, got, out.Bytes())
		}
		var rep report
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.Schema != "agent-report/v1" ||
			rep.Project != "casus" || rep.Status != status || rep.Result.Accepted != (code == 0) {
			t.Fatalf("bad report: %s, %v", out.Bytes(), err)
		}
		return rep
	}
	o := invoke(0, "ok", "demo").Result.Observations
	path := filepath.Join(t.TempDir(), "observations.json")
	args := []string{"check", "--observations", path}
	invoke(1, "error", args...)
	write := func() {
		t.Helper()
		b, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	invoke(0, "ok", args...)
	o.DuplicateUnchanged = false
	o.ResumedBytes = 0
	write()
	if got := invoke(1, "attention", args...); len(got.Result.Failures) != 2 {
		t.Fatalf("missing failures: %+v", got)
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(1, "error", args...)
}
