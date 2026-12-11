// SPDX-License-Identifier: GPL-2.0-or-later

package golden

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recorder is a testing.TB that records failures instead of failing.
type recorder struct {
	testing.TB
	msgs []string
}

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, args ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}

// isolated runs a test in a temp directory holding testdata/match.golden, with
// -update off, so these tests neither depend on nor rewrite real golden files.
func isolated(t *testing.T) {
	t.Helper()
	old := *update
	*update = false
	t.Cleanup(func() { *update = old })
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "testdata", "match.golden"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func TestAssertMatches(t *testing.T) {
	isolated(t)
	r := &recorder{TB: t}
	Assert(r, "match", []byte("one\ntwo\nthree\n"))
	if len(r.msgs) != 0 {
		t.Fatalf("equal bytes failed: %v", r.msgs)
	}
}

func TestAssertReportsLine(t *testing.T) {
	isolated(t)
	r := &recorder{TB: t}
	Assert(r, "match", []byte("one\nTWO\nthree\n"))
	if len(r.msgs) != 1 {
		t.Fatalf("want one failure, got %v", r.msgs)
	}
	for _, want := range []string{"line 2", `"two"`, `"TWO"`} {
		if !strings.Contains(r.msgs[0], want) {
			t.Errorf("message %q lacks %q", r.msgs[0], want)
		}
	}
}

func TestAssertReportsMissingLine(t *testing.T) {
	isolated(t)
	r := &recorder{TB: t}
	Assert(r, "match", []byte("one\ntwo\n"))
	if len(r.msgs) != 1 || !strings.Contains(r.msgs[0], "line 3") {
		t.Fatalf("want a failure at line 3, got %v", r.msgs)
	}
}

func TestJSONStable(t *testing.T) {
	got := string(JSON(t, map[string]int{"b": 2, "a": 1}))
	if want := "{\n\t\"a\": 1,\n\t\"b\": 2\n}\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
