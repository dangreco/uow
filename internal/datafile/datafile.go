// SPDX-License-Identifier: GPL-2.0-or-later

// Package datafile reads the YAML data files of uow (personas, quirks):
// which files of a directory count, strict decoding, and errors that name
// the file and line.
package datafile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// List lists the *.yaml files directly in dir, sorted by name, leaving out
// directories and hidden files (editor and package-manager leftovers).
func List(fsys fs.FS, dir string) ([]string, error) {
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

// Doc is one YAML document of a file.
type Doc struct {
	Line int        // where the document starts (its "---", or line 1)
	Root *yaml.Node // the document's content
}

// Documents reads all documents of a file. Empty documents (a trailing
// "---") are left out; a file with no document at all is an error. Errors
// name the file as shown.
func Documents(fsys fs.FS, file, shown string) ([]Doc, error) {
	f, err := fsys.Open(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", shown, err)
	}
	defer f.Close()
	dec := yaml.NewDecoder(f)
	var docs []Doc
	for {
		var n yaml.Node
		err := dec.Decode(&n)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, FileError(shown, err)
		}
		if root := n.Content[0]; root.Tag != "!!null" {
			docs = append(docs, Doc{n.Line, root})
		}
	}
	if len(docs) == 0 {
		return nil, FileError(shown, Errorf(1, "empty file"))
	}
	return docs, nil
}

// Strict decodes a mapping node into T and rejects keys T does not have;
// Node.Decode alone would not. It checks the top-level keys only: a value
// that is itself a mapping must stay a yaml.Node in T, and be decoded with
// Strict in turn, or its unknown keys go unnoticed.
func Strict[T any](n *yaml.Node) (T, error) {
	var v T
	if n.Kind == yaml.MappingNode {
		known := map[string]bool{}
		for f := range reflect.TypeFor[T]().Fields() {
			known[f.Tag.Get("yaml")] = true
		}
		for i := 0; i < len(n.Content); i += 2 {
			if k := n.Content[i]; !known[k.Value] {
				return v, At(k, "unknown key %q", k.Value)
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

// Errorf is a problem at a line; FileError adds the file.
func Errorf(line int, format string, args ...any) error {
	return &lineError{line, fmt.Sprintf(format, args...)}
}

// At is a problem at a node's line.
func At(n *yaml.Node, format string, args ...any) error {
	return Errorf(n.Line, format, args...)
}

var yamlLine = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)

// FileError prefixes err with file and line: "ual6.yaml:4: unknown naming".
func FileError(file string, err error) error {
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
