// SPDX-License-Identifier: GPL-2.0-or-later

package golden

import (
	"fmt"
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

func TestAssertMatches(t *testing.T) {
	r := &recorder{TB: t}
	Assert(r, "match", []byte("one\ntwo\nthree\n"))
	if len(r.msgs) != 0 {
		t.Fatalf("equal bytes failed: %v", r.msgs)
	}
}

func TestAssertReportsLine(t *testing.T) {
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
