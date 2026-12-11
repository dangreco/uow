// SPDX-License-Identifier: GPL-2.0-or-later

package persona

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/dangreco/uow/internal/domain/radio"
	"github.com/dangreco/uow/internal/inform"
)

// Builtin holds the built-in data: data/personas/*.yaml and data/caps/*.yaml.
//
//go:embed data
var Builtin embed.FS

const (
	personasDir = "data/personas"
	capsDir     = "data/caps"
)

// personaFile is the schema of a persona file. The structured values stay
// yaml.Node so that errors in them can name their line.
type personaFile struct {
	Code           string    `yaml:"code"`
	Display        string    `yaml:"display"`
	Firmware       string    `yaml:"firmware"`
	Gen            int       `yaml:"gen"`
	Naming         yaml.Node `yaml:"naming"`
	RearUplinkPort int       `yaml:"rear_uplink_port"`
	Caps           yaml.Node `yaml:"caps"` // a set name or an inline capsFile
	Radios         yaml.Node `yaml:"radios"`
}

type radioFile struct {
	Band  string `yaml:"band"`
	NSS   int    `yaml:"nss"`
	MinTx int    `yaml:"min_tx"`
	MaxTx int    `yaml:"max_tx"`
}

// capsFile is the schema of a caps set, in data/caps or inline in a persona.
type capsFile struct {
	MeasuredOn string    `yaml:"measured_on"`
	FWCaps     int64     `yaml:"fw_caps"`
	FW2Caps    int64     `yaml:"fw2_caps"`
	WifiCaps   int64     `yaml:"wifi_caps"`
	WifiCaps2  int64     `yaml:"wifi_caps2"`
	Radios     yaml.Node `yaml:"radios"` // band -> radioCapsFile
}

type radioCapsFile struct {
	IEEEModes  int64 `yaml:"ieee_modes"`
	RadioCaps  int64 `yaml:"radio_caps"`
	RadioCaps2 int64 `yaml:"radio_caps2"`
	Is11ac     bool  `yaml:"is_11ac"`
	HasDFS     bool  `yaml:"has_dfs"`
	HasFCCDFS  bool  `yaml:"has_fcc_dfs"`
	MinTx      int   `yaml:"min_tx"`
	MaxTx      int   `yaml:"max_tx"`
	NSS        int   `yaml:"nss"`
}

// Applied is an override file that took effect, and the persona code it set.
type Applied struct{ File, Code string }

// LoadCatalog reads the personas from builtin's data/personas and the caps
// sets from its data/caps. overrides, which may be nil, holds persona files
// only, *.yaml at its root; they may name the built-in caps sets. A persona
// from an override file replaces the one with the same code entirely, files
// later in name order replacing earlier ones. It returns the override files
// applied, in order, each with the code it set. label is the name of the
// overrides directory in error messages ("<label>/x.yaml:4: ...").
func LoadCatalog(builtin, overrides fs.FS, label string) (Catalog, []Applied, error) {
	sets, err := loadCapsSets(builtin)
	if err != nil {
		return Catalog{}, nil, err
	}
	byCode := map[string]Persona{}
	origin := map[string]string{}
	names, err := yamlFiles(builtin, personasDir)
	if err != nil {
		return Catalog{}, nil, err
	}
	if len(names) == 0 {
		return Catalog{}, nil, fmt.Errorf("no personas in %s", personasDir)
	}
	for _, name := range names {
		file := path.Join(personasDir, name)
		p, err := loadPersona(builtin, file, file, sets)
		if err != nil {
			return Catalog{}, nil, err
		}
		if first, dup := origin[p.Code]; dup {
			return Catalog{}, nil, fmt.Errorf("%s: code %s is already defined in %s", file, p.Code, first)
		}
		byCode[p.Code], origin[p.Code] = p, file
	}
	var applied []Applied
	if overrides != nil {
		names, err := yamlFiles(overrides, ".")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Catalog{}, nil, fmt.Errorf("%s: %w", label, err)
		}
		for _, name := range names {
			p, err := loadPersona(overrides, name, path.Join(label, name), sets)
			if err != nil {
				return Catalog{}, nil, err
			}
			byCode[p.Code] = p
			applied = append(applied, Applied{File: name, Code: p.Code})
		}
	}
	return newCatalog(byCode), applied, nil
}

// yamlFiles lists the *.yaml files directly in dir, sorted by name, leaving
// out directories and hidden files (editor and package-manager leftovers).
func yamlFiles(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && path.Ext(e.Name()) == ".yaml" {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func loadCapsSets(fsys fs.FS) (map[string]Caps, error) {
	names, err := yamlFiles(fsys, capsDir)
	if err != nil {
		return nil, err
	}
	sets := make(map[string]Caps, len(names))
	for _, name := range names {
		file := path.Join(capsDir, name)
		cf, err := decodeFile[capsFile](fsys, file, file)
		if err != nil {
			return nil, err
		}
		c, err := buildCaps(strings.TrimSuffix(name, ".yaml"), cf)
		if err != nil {
			return nil, fileError(file, err)
		}
		sets[c.Name] = c
	}
	return sets, nil
}

func loadPersona(fsys fs.FS, file, shown string, sets map[string]Caps) (Persona, error) {
	pf, err := decodeFile[personaFile](fsys, file, shown)
	if err != nil {
		return Persona{}, err
	}
	p, err := buildPersona(pf, sets)
	if err != nil {
		return Persona{}, fileError(shown, err)
	}
	return p, nil
}

func buildPersona(pf personaFile, sets map[string]Caps) (Persona, error) {
	for _, req := range []struct{ key, val string }{{"code", pf.Code}, {"display", pf.Display}, {"firmware", pf.Firmware}} {
		if req.val == "" {
			return Persona{}, &lineError{1, "missing " + req.key}
		}
	}
	p := Persona{Code: strings.ToUpper(pf.Code), Display: pf.Display, Firmware: pf.Firmware,
		Gen: pf.Gen, RearUplinkPort: pf.RearUplinkPort}

	if pf.Naming.Kind == 0 {
		return Persona{}, &lineError{1, "missing naming"}
	}
	var err error
	if p.Naming, err = ParseNaming(pf.Naming.Value); err != nil {
		return Persona{}, at(&pf.Naming, "%v", err)
	}

	switch pf.Caps.Kind {
	case 0:
		return Persona{}, &lineError{1, "missing caps"}
	case yaml.ScalarNode:
		set, ok := sets[pf.Caps.Value]
		if !ok {
			return Persona{}, at(&pf.Caps, "unknown caps set %q", pf.Caps.Value)
		}
		p.Caps = set
	case yaml.MappingNode:
		cf, err := strict[capsFile](&pf.Caps)
		if err != nil {
			return Persona{}, err
		}
		if p.Caps, err = buildCaps("", cf); err != nil {
			return Persona{}, err
		}
	default:
		return Persona{}, at(&pf.Caps, "caps must be a set name or a mapping")
	}

	if pf.Radios.Kind != yaml.SequenceNode || len(pf.Radios.Content) == 0 {
		line := 1
		if pf.Radios.Kind != 0 {
			line = pf.Radios.Line
		}
		return Persona{}, &lineError{line, "radios needs at least one radio"}
	}
	seen := map[radio.Band]bool{}
	for _, n := range pf.Radios.Content {
		rf, err := strict[radioFile](n)
		if err != nil {
			return Persona{}, err
		}
		band, err := radio.ParseBand(rf.Band)
		if err != nil {
			return Persona{}, at(n, "%v", err)
		}
		if seen[band] {
			return Persona{}, at(n, "band %s listed twice", band)
		}
		seen[band] = true
		p.Radios = append(p.Radios, Radio{Band: band, NSS: rf.NSS, MinTx: rf.MinTx, MaxTx: rf.MaxTx})
	}
	return p, nil
}

func buildCaps(name string, cf capsFile) (Caps, error) {
	c := Caps{Name: name, MeasuredOn: strings.ToUpper(cf.MeasuredOn),
		FWCaps: cf.FWCaps, FW2Caps: cf.FW2Caps, WifiCaps: cf.WifiCaps, WifiCaps2: cf.WifiCaps2,
		Radios: map[radio.Band]inform.RadioProfile{}}
	switch cf.Radios.Kind {
	case 0:
		return c, nil
	case yaml.MappingNode:
	default:
		return Caps{}, at(&cf.Radios, "radios must map bands to radio capabilities")
	}
	for i := 0; i+1 < len(cf.Radios.Content); i += 2 {
		key, val := cf.Radios.Content[i], cf.Radios.Content[i+1]
		band, err := radio.ParseBand(key.Value)
		if err != nil {
			return Caps{}, at(key, "%v", err)
		}
		if _, dup := c.Radios[band]; dup {
			return Caps{}, at(key, "band %s listed twice", band)
		}
		rc, err := strict[radioCapsFile](val)
		if err != nil {
			return Caps{}, err
		}
		c.Radios[band] = inform.RadioProfile{IEEEModes: rc.IEEEModes, RadioCaps: rc.RadioCaps, RadioCaps2: rc.RadioCaps2,
			Is11ac: rc.Is11ac, HasDFS: rc.HasDFS, HasFCCDFS: rc.HasFCCDFS, MinTx: rc.MinTx, MaxTx: rc.MaxTx, NSS: rc.NSS}
	}
	return c, nil
}

// decodeFile reads the one YAML document of a file into T, rejecting unknown
// keys and further documents (an empty trailing one is fine). Errors name
// the file as shown.
func decodeFile[T any](fsys fs.FS, file, shown string) (T, error) {
	var v T
	f, err := fsys.Open(file)
	if err != nil {
		return v, fmt.Errorf("%s: %w", shown, err)
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(&v); err != nil {
		if errors.Is(err, io.EOF) {
			err = &lineError{1, "empty file"}
		}
		return v, fileError(shown, err)
	}
	var extra yaml.Node
	switch err := dec.Decode(&extra); {
	case errors.Is(err, io.EOF):
	case err != nil:
		return v, fileError(shown, err)
	case len(extra.Content) != 1 || extra.Content[0].Tag != "!!null":
		return v, fileError(shown, &lineError{extra.Line, "one persona per file"})
	}
	return v, nil
}

// strict decodes a mapping node into T and rejects keys T does not have;
// Node.Decode alone would not.
func strict[T any](n *yaml.Node) (T, error) {
	var v T
	if n.Kind == yaml.MappingNode {
		known := map[string]bool{}
		for f := range reflect.TypeFor[T]().Fields() {
			known[f.Tag.Get("yaml")] = true
		}
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i]; !known[k.Value] {
				return v, at(k, "unknown key %q", k.Value)
			}
		}
	}
	err := n.Decode(&v)
	return v, err
}

// lineError is a problem at a line of the file being loaded.
type lineError struct {
	line int
	msg  string
}

func (e *lineError) Error() string { return fmt.Sprintf("line %d: %s", e.line, e.msg) }

func at(n *yaml.Node, format string, args ...any) error {
	return &lineError{n.Line, fmt.Sprintf(format, args...)}
}

var yamlLine = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)

// fileError prefixes err with file and line: "ual6.yaml:4: unknown naming".
func fileError(file string, err error) error {
	var le *lineError
	if errors.As(err, &le) {
		return fmt.Errorf("%s:%d: %s", file, le.line, le.msg)
	}
	msgs := []string{err.Error()}
	if te, ok := errors.AsType[*yaml.TypeError](err); ok {
		msgs = te.Errors
	}
	var out []error
	for _, m := range msgs {
		if sub := yamlLine.FindStringSubmatch(m); sub != nil {
			out = append(out, fmt.Errorf("%s:%s: %s", file, sub[1], sub[2]))
		} else {
			out = append(out, fmt.Errorf("%s: %s", file, m))
		}
	}
	return errors.Join(out...)
}
