package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLICheckSucceedsForExamplesWithoutWriting(t *testing.T) {
	// The default build location (<overlay>/build) must stay absent.
	for _, format := range []string{"deck", "kongctl"} {
		for _, env := range []string{"dev", "prod"} {
			dir := filepath.Join("..", "..", "examples", format, "overlays", env)
			var stdout, stderr bytes.Buffer
			if err := run([]string{"check", dir}, &stdout, &stderr); err != nil {
				t.Fatalf("%s/%s: %v", format, env, err)
			}
			if stdout.Len() != 0 {
				t.Fatalf("%s/%s: check wrote to stdout: %q", format, env, stdout.String())
			}
			if want := "Checked " + format + " overlay: " + dir + "\n"; stderr.String() != want {
				t.Fatalf("%s/%s: stderr %q, want %q", format, env, stderr.String(), want)
			}
			if _, err := os.Lstat(filepath.Join(dir, "build")); !os.IsNotExist(err) {
				t.Fatalf("%s/%s: check created the default build directory", format, env)
			}
		}
	}
}

func TestCLICheckFailureAndUsage(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "deck", "overlays", "prod")
	for _, args := range [][]string{{"check", "--help"}, {"check", "-h"}, {"check", dir, "--help"}, {"check", "-h", dir}} {
		var stdout, stderr bytes.Buffer
		if err := run(args, &stdout, &stderr); err != nil || !strings.Contains(stdout.String(), "kongweave check") || stderr.Len() != 0 {
			t.Fatalf("%v: %v (stdout %d bytes, stderr %d bytes)", args, err, stdout.Len(), stderr.Len())
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"check"}, "provide one overlay directory"},
		{[]string{"check", dir, "extra"}, "unexpected positional arguments"},
		{[]string{"check", "--", dir, "extra"}, "unexpected positional arguments"},
		{[]string{"check", dir, "-o", "x"}, "flag provided but not defined: -o"},
		{[]string{"check", "--kind", "plugins", dir}, "flag provided but not defined: -kind"},
		{[]string{"check", filepath.Join(t.TempDir(), "missing")}, "cannot open overlay"},
	} {
		var stdout, stderr bytes.Buffer
		err := run(c.args, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%v: got %v, want %q", c.args, err, c.want)
		}
		if stdout.Len() != 0 || stderr.Len() != 0 {
			t.Fatalf("%v: unexpected output stdout=%q stderr=%q", c.args, stdout.String(), stderr.String())
		}
	}
	// The terminator is handled like in the other commands.
	var stdout, stderr bytes.Buffer
	if err := run([]string{"check", "--", dir}, &stdout, &stderr); err != nil || !strings.HasPrefix(stderr.String(), "Checked deck overlay: ") {
		t.Fatalf("-- DIR: %v / %q", err, stderr.String())
	}
}

func TestCLICheckReportsAssetFailureWithoutWriting(t *testing.T) {
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "base", "config.yaml"), "apis: [{ref: api, description: !file PRIVATE-NAME.md}]\n")
	overlay := filepath.Join(root, "overlays", "dev")
	write(filepath.Join(overlay, "overlay.yaml"), "apiVersion: kongweave/v1alpha1\nformat: kongctl\nbase:\n  file: ../../base/config.yaml\n")
	var stdout, stderr bytes.Buffer
	err := run([]string{"check", overlay}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "cannot access asset") || strings.Contains(err.Error(), "PRIVATE-NAME") {
		t.Fatalf("unexpected error: %v", err)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("failed check printed output: %q %q", stdout.String(), stderr.String())
	}
	if _, err := os.Lstat(filepath.Join(overlay, "build")); !os.IsNotExist(err) {
		t.Fatal("failed check created the default build directory")
	}
	entries, _ := os.ReadDir(overlay)
	if len(entries) != 1 {
		t.Fatalf("overlay directory changed: %d entries", len(entries))
	}
}
