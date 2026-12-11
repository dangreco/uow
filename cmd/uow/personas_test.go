// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dangreco/uow/internal/persona"
)

func TestPersonasLine(t *testing.T) {
	if got, want := personasLine(68, nil), "personas: 68; no overrides"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	got := personasLine(68, []persona.Override{{File: "a.yaml", Code: "UAL6"}, {File: "b.yaml", Code: "UAL6"}, {File: "c.yaml", Code: "X1"}})
	want := "personas: 68; overrides: a.yaml (UAL6), b.yaml (UAL6, replaces a.yaml), c.yaml (X1)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLoadPersonasErrorNamesTheDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte("code: X1\nnaming: nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := loadPersonas(dir)
	if err == nil || !strings.HasPrefix(err.Error(), filepath.Join(dir, "x.yaml")+":") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadPersonasMissingDir(t *testing.T) {
	cat, applied, err := loadPersonas(filepath.Join(t.TempDir(), "absent"))
	if err != nil || len(applied) != 0 || len(cat.All()) == 0 {
		t.Fatalf("%d personas, applied %v, err %v", len(cat.All()), applied, err)
	}
}
