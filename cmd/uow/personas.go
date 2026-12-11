// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dangreco/uow/internal/domain/radio"
	"github.com/dangreco/uow/internal/persona"
)

// loadPersonas reads the built-in personas and the overrides in dir (none if
// dir does not exist). Errors name the file as dir/file:line.
func loadPersonas(dir string) (persona.Catalog, []persona.Applied, error) {
	var overrides fs.FS
	switch _, err := os.Stat(dir); {
	case err == nil:
		overrides = os.DirFS(dir)
	case !errors.Is(err, fs.ErrNotExist):
		return persona.Catalog{}, nil, err
	}
	cat, applied, err := persona.LoadCatalog(persona.Builtin, overrides)
	if err != nil {
		lines := strings.Split(err.Error(), "\n")
		for i, l := range lines {
			lines[i] = filepath.Join(dir, l)
		}
		return persona.Catalog{}, nil, errors.New(strings.Join(lines, "\n"))
	}
	return cat, applied, nil
}

// personasLine is the startup log line: the size of the catalogue and which
// override file set which persona code, and which earlier file it replaced.
func personasLine(n int, applied []persona.Applied) string {
	if len(applied) == 0 {
		return fmt.Sprintf("personas: %d; no overrides", n)
	}
	var parts []string
	setBy := map[string]string{} // code -> last file that set it
	for _, a := range applied {
		what := a.Code
		if prev, ok := setBy[a.Code]; ok {
			what += ", replaces " + prev
		}
		setBy[a.Code] = a.File
		parts = append(parts, fmt.Sprintf("%s (%s)", a.File, what))
	}
	return fmt.Sprintf("personas: %d; overrides: %s", n, strings.Join(parts, ", "))
}

// personaLine is one row of -models and -suggest.
func personaLine(p persona.Persona) string {
	bands := make([]string, len(p.Radios))
	for i, r := range p.Radios {
		bands[i] = r.Band.UniFi()
	}
	return fmt.Sprintf("%-8s %-28s Wi-Fi %d  %s", p.Code, p.Display, p.Gen, strings.Join(bands, "+"))
}

// bandsOf lists the bands for the "this AP" line of -suggest.
func bandsOf(bands []radio.Band) []string {
	out := make([]string, len(bands))
	for i, b := range bands {
		out[i] = b.UniFi()
	}
	return out
}
