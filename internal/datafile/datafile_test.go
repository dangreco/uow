// SPDX-License-Identifier: GPL-2.0-or-later

package datafile

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestListSkipsWhatIsNotAData(t *testing.T) {
	fsys := fstest.MapFS{}
	for _, n := range []string{"b.yaml", "a.yaml", "c.yaml.bak", ".d.yaml", "README", "sub/x.yaml"} {
		fsys[n] = &fstest.MapFile{}
	}
	got, err := List(fsys, ".")
	if want := []string{"a.yaml", "b.yaml"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("List = %v, %v; want %v", got, err, want)
	}
}

func TestDocuments(t *testing.T) {
	fsys := fstest.MapFS{"x.yaml": {Data: []byte("a: 1\n---\nb: 2\n---\n")}, "e.yaml": {Data: []byte("# nothing\n")}}
	docs, err := Documents(fsys, "x.yaml", "d/x.yaml")
	if err != nil || len(docs) != 2 || docs[0].Line != 1 || docs[1].Line != 2 || docs[1].Root.Line != 3 {
		t.Fatalf("docs %+v, err %v", docs, err)
	}
	if _, err := Documents(fsys, "e.yaml", "d/e.yaml"); err == nil || !strings.HasPrefix(err.Error(), "d/e.yaml:1: ") {
		t.Fatalf("err = %v", err)
	}
}
