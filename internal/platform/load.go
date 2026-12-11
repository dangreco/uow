// SPDX-License-Identifier: GPL-2.0-or-later

package platform

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"go.yaml.in/yaml/v3"

	"github.com/dangreco/uow/internal/datafile"
)

// Builtin holds the built-in quirks: data/quirks/*.yaml.
//
//go:embed data
var Builtin embed.FS

const quirksDir = "data/quirks"

// quirkFile is the schema of one quirk document. The values stay yaml.Node
// so that errors in them can name their line.
type quirkFile struct {
	Match          yaml.Node `yaml:"match"`
	Why            string    `yaml:"why"`
	LEDIdleDefault yaml.Node `yaml:"led_idle_default"`
}

type matchFile struct {
	Driver     yaml.Node `yaml:"driver"`
	BoardName  yaml.Node `yaml:"board_name"`
	BoardModel yaml.Node `yaml:"board_model"`
	Release    yaml.Node `yaml:"release"`
}

// LoadQuirks reads the quirks from builtin's data/quirks, then from
// overrides, which may be nil: *.yaml at its root. Files go in name order
// and a file may hold several documents, one quirk each; Resolve lets later
// quirks win. label is the name of the overrides directory in error messages
// ("<label>/x.yaml:4: ...").
func LoadQuirks(builtin, overrides fs.FS, label string) ([]Quirk, error) {
	names, err := datafile.List(builtin, quirksDir)
	if err != nil {
		return nil, err
	}
	var qs []Quirk
	for _, name := range names {
		file := path.Join(quirksDir, name)
		more, err := loadFile(builtin, file, file, false)
		if err != nil {
			return nil, err
		}
		qs = append(qs, more...)
	}
	if overrides != nil {
		names, err := datafile.List(overrides, ".")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		for _, name := range names {
			more, err := loadFile(overrides, name, path.Join(label, name), true)
			if err != nil {
				return nil, err
			}
			qs = append(qs, more...)
		}
	}
	return qs, nil
}

func loadFile(fsys fs.FS, file, shown string, override bool) ([]Quirk, error) {
	docs, err := datafile.Documents(fsys, file, shown)
	if err != nil {
		return nil, err
	}
	var qs []Quirk
	for _, d := range docs {
		q, err := buildQuirk(d.Root)
		if err != nil {
			return nil, datafile.FileError(shown, err)
		}
		q.File, q.Line, q.Override = shown, d.Root.Line, override
		qs = append(qs, q)
	}
	return qs, nil
}

func buildQuirk(root *yaml.Node) (Quirk, error) {
	qf, err := datafile.Strict[quirkFile](root)
	if err != nil {
		return Quirk{}, err
	}
	q := Quirk{Why: qf.Why}
	if qf.Match.Kind == 0 {
		return Quirk{}, datafile.At(root, "missing match")
	}
	if qf.Why == "" {
		return Quirk{}, datafile.At(root, "missing why")
	}
	if qf.Match.Kind != yaml.MappingNode {
		return Quirk{}, datafile.At(&qf.Match, "match must be a mapping")
	}
	mf, err := datafile.Strict[matchFile](&qf.Match)
	if err != nil {
		return Quirk{}, err
	}
	for _, f := range []struct {
		key string
		n   *yaml.Node
		to  *string
	}{
		{"driver", &mf.Driver, &q.Match.Driver},
		{"board_name", &mf.BoardName, &q.Match.BoardName},
		{"board_model", &mf.BoardModel, &q.Match.BoardModel},
		{"release", &mf.Release, &q.Match.Release},
	} {
		if f.n.Kind == 0 {
			continue
		}
		if f.n.Kind != yaml.ScalarNode || f.n.Value == "" {
			return Quirk{}, datafile.At(f.n, "%s must be a pattern", f.key)
		}
		if _, err := path.Match(f.n.Value, ""); err != nil {
			return Quirk{}, datafile.At(f.n, "%s: bad pattern %q", f.key, f.n.Value)
		}
		*f.to = f.n.Value
	}
	if q.Match == (Match{}) {
		return Quirk{}, datafile.At(&qf.Match, "match needs at least one of driver, board_name, board_model, release")
	}
	if qf.LEDIdleDefault.Kind != 0 {
		if q.Behaviour.LEDIdleDefault, err = ParseLEDIdle(qf.LEDIdleDefault.Value); err != nil {
			return Quirk{}, datafile.At(&qf.LEDIdleDefault, "%v", err)
		}
	}
	return q, nil
}
