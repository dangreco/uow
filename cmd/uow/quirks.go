// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dangreco/uow/internal/platform"
)

// loadQuirks reads the built-in quirks and the overrides in dir (none if dir
// does not exist). Errors name the file as dir/file:line.
func loadQuirks(dir string) ([]platform.Quirk, error) {
	overrides, err := overridesFS(dir)
	if err != nil {
		return nil, err
	}
	return platform.LoadQuirks(platform.Builtin, overrides, dir)
}

// quirksLine is the startup log line: how many quirks there are and which
// override files they come from.
func quirksLine(qs []platform.Quirk) string {
	var files []string
	for _, q := range qs {
		if q.Override && !slices.Contains(files, q.File) {
			files = append(files, q.File)
		}
	}
	if len(files) == 0 {
		return fmt.Sprintf("quirks: %d; no overrides", len(qs))
	}
	return fmt.Sprintf("quirks: %d; overrides: %s", len(qs), strings.Join(files, ", "))
}

// platformReport is the output of -platform: the facts, the quirks that
// apply to them and what they decide.
func platformReport(p platform.Platform) string {
	var b strings.Builder
	f := p.Facts
	fmt.Fprintf(&b, "board:   %s (%s)\nrelease: %s\n", f.BoardName, f.BoardModel, f.Release)
	if len(f.Phys) == 0 {
		b.WriteString("phys:    none\n")
	}
	for _, ph := range f.Phys {
		fmt.Fprintf(&b, "phy:     %s %s\n", ph.Name, ph.Driver)
	}
	if len(p.Applied) == 0 {
		b.WriteString("quirks:  none applied\n")
	}
	for _, a := range p.Applied {
		fmt.Fprintf(&b, "quirk:   %s:%d %s", a.Quirk.File, a.Quirk.Line, a.Quirk.Why)
		if len(a.Overrode) > 0 {
			fmt.Fprintf(&b, " (overrides %s)", strings.Join(a.Overrode, ", "))
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "led_idle_default: %s\n", p.Behaviour.LEDIdleDefault)
	return b.String()
}
