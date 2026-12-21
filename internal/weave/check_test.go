package weave

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// snapshot lists every entry under root with its type and size, without
// following symlinks, so any created file or directory shows up in a diff.
func snapshot(t *testing.T, root string) []string {
	t.Helper()
	var entries []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		entries = append(entries, fmt.Sprintf("%s %s %d", rel, info.Mode().Type(), info.Size()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(entries)
	return entries
}

func TestCheckAcceptsExamplesWithoutWriting(t *testing.T) {
	for _, format := range []string{"deck", "kongctl"} {
		for _, env := range []string{"dev", "prod"} {
			t.Run(format+"/"+env, func(t *testing.T) {
				dir := filepath.Join("..", "..", "examples", format, "overlays", env)
				examples := filepath.Join("..", "..", "examples")
				before := snapshot(t, examples)
				if err := mustLoad(t, dir).Check(); err != nil {
					t.Fatal(err)
				}
				if after := snapshot(t, examples); strings.Join(before, "\n") != strings.Join(after, "\n") {
					t.Fatal("Check changed the examples tree")
				}
			})
		}
	}
}

func TestCheckRejectsWhatWriteRejects(t *testing.T) {
	const secret = "PRIVATE-VALUE"
	kongctlDoc := "apis: [{ref: api, description: !file doc.md}]\n"
	cases := map[string]struct {
		base   string
		setup  func(t *testing.T, base string)
		format string
		want   []string
	}{
		"missing asset": {
			base:   kongctlDoc,
			format: "kongctl",
			want:   []string{"cannot access asset", "value withheld"},
		},
		"symlink escape": {
			base:   kongctlDoc,
			format: "kongctl",
			setup: func(t *testing.T, base string) {
				outside := filepath.Join(t.TempDir(), "outside.md")
				write(t, outside, secret)
				if err := os.Symlink(outside, filepath.Join(base, "doc.md")); err != nil {
					t.Skip(err)
				}
			},
			want: []string{"asset must stay within its declaring file's directory"},
		},
		"oversized asset": {
			base:   kongctlDoc,
			format: "kongctl",
			setup: func(t *testing.T, base string) {
				write(t, filepath.Join(base, "doc.md"), strings.Repeat("x", maxFileSize+1))
			},
			want: []string{"file exceeds 10 MiB limit"},
		},
		"non-empty deck flags": {
			base:   "control_planes: [{ref: cp, _deck: {files: [gw.yaml], flags: ['--header=" + secret + "']}}]\n",
			format: "kongctl",
			setup: func(t *testing.T, base string) {
				write(t, filepath.Join(base, "gw.yaml"), "_format_version: '3.0'\n")
			},
			want: []string{"_deck.flags are unsupported"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, c.format, c.base, "")
			base := filepath.Join(dir, "..", "..", "base")
			if c.setup != nil {
				c.setup(t, base)
			}
			r := mustLoad(t, dir)
			root := filepath.Join(dir, "..", "..")
			before := snapshot(t, root)
			err := r.Check()
			assertError(t, err, c.want...)
			if strings.Contains(err.Error(), secret) {
				t.Fatal("diagnostic leaked a configuration value")
			}
			if after := snapshot(t, root); strings.Join(before, "\n") != strings.Join(after, "\n") {
				t.Fatal("failed Check changed the file tree")
			}
			// Check and Write must agree on every failure.
			assertError(t, r.Write(filepath.Join(t.TempDir(), "out")), c.want...)
		})
	}
}

func TestCheckCreatesNothingAndKeepsEngineUsable(t *testing.T) {
	dir := fixture(t, "kongctl", "control_planes: [{ref: cp, name: cp, _deck: {files: [gw.yaml]}}]\napis: [{ref: api, description: !file doc.md}]\n", "")
	base := filepath.Join(dir, "..", "..", "base")
	write(t, filepath.Join(base, "gw.yaml"), "_format_version: '3.0'\nservices: []\n")
	write(t, filepath.Join(base, "doc.md"), "doc\n")
	r := mustLoad(t, dir)
	root := filepath.Join(dir, "..", "..")
	before := snapshot(t, root)
	before2 := encodeOrFatal(t, r)
	for range 2 {
		if err := r.Check(); err != nil {
			t.Fatal(err)
		}
	}
	if after := snapshot(t, root); strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatal("Check created files or directories")
	}
	if !bytes.Equal(before2, encodeOrFatal(t, r)) {
		t.Fatal("Check changed engine state")
	}
	out := filepath.Join(t.TempDir(), "out")
	if err := r.Write(out); err != nil {
		t.Fatalf("Write after Check: %v", err)
	}
}

func encodeOrFatal(t *testing.T, r *Result) []byte {
	t.Helper()
	b, err := encode(r.e.root)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWriteReportsExistingOutputBeforeValidation(t *testing.T) {
	dir := fixture(t, "kongctl", "apis: [{ref: api, description: !file missing.md}]\n", "")
	r := mustLoad(t, dir)
	out := t.TempDir()
	assertError(t, r.Write(out), "output already exists")
}
