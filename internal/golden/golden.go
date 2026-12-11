// SPDX-License-Identifier: GPL-2.0-or-later

// Package golden compares test output with golden files kept in the testdata
// directory of the package under test. Run the tests with -update to write
// the files instead of comparing.
package golden

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

// Assert compares got with testdata/<name>.golden. With -update it writes the
// file instead. A mismatch fails the test with the first differing line.
func Assert(t testing.TB, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Errorf("golden %s: %v", name, err)
			return
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Errorf("golden %s: %v", name, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("golden %s: %v (run with -update to create it)", name, err)
		return
	}
	if string(want) == string(got) {
		return
	}
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := range max(len(g), len(w)) {
		gl, wl := "<end of output>", "<end of file>"
		if i < len(g) {
			gl = quote(g[i])
		}
		if i < len(w) {
			wl = quote(w[i])
		}
		if gl != wl {
			t.Errorf("golden %s differs at line %d:\n got: %s\nwant: %s", name, i+1, gl, wl)
			return
		}
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// JSON renders v as indented JSON with a trailing newline, for Assert.
func JSON(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "\t")
	if err != nil {
		t.Fatalf("golden json: %v", err)
	}
	return append(b, '\n')
}
