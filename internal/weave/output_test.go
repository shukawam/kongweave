package weave

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBundleNormalizesCollectionsToBlockStyle(t *testing.T) {
	base := `{_format_version: "3.0", services: [{name: api, host: 'base.example.com', tags: [], routes: [{name: echo, paths: ["/echo"]}]}]}
`
	patch := `patches:
  - op: add
    target: {kind: plugins, name: rate-limiting, scope: {service: api}}
    value: {name: rate-limiting, instance_name: x, config: {minute: 5, labels: {}}}
`
	want := `_format_version: "3.0"
services:
  - name: api
    host: 'base.example.com'
    tags: []
    routes:
      - name: echo
        paths:
          - "/echo"
    plugins:
      - name: rate-limiting
        instance_name: x
        config:
          minute: 5
          labels: {}
`
	r := mustLoad(t, fixture(t, "deck", base, patch))
	before := encodeOrFatal(t, r)
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")
	for _, out := range []string{first, second} {
		if err := r.Write(out); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.Join(first, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("config.yaml:\n%s\nwant:\n%s", got, want)
	}
	assertBundlesEqual(t, first, second)
	if string(encodeOrFatal(t, r)) != string(before) {
		t.Fatal("Write changed engine state")
	}
}

func TestBundleNormalizesTaggedCollections(t *testing.T) {
	base := `apis: [{ref: api, name: !env {var: NAME}, description: !secret {parts: [a, !env B]}, labels: !lookup {name: x}}]
`
	want := `apis:
  - ref: api
    name: !env
      var: NAME
    description: !secret
      parts:
        - a
        - !env B
    labels: !lookup
      name: x
`
	out := filepath.Join(t.TempDir(), "bundle")
	if err := mustLoad(t, fixture(t, "kongctl", base, "")).Write(out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("config.yaml:\n%s\nwant:\n%s", got, want)
	}
}

// yaml.v3 quotes an empty plain scalar inside a flow collection, so it then
// reads back as a string. Block output must keep such values null.
func TestBundleKeepsImplicitNullsFromFlowCollections(t *testing.T) {
	base := `{_format_version: "3.0", plugins: [{name: custom, config: {nullable: }}]}
`
	want := `_format_version: "3.0"
plugins:
  - name: custom
    config:
      nullable:
`
	out := filepath.Join(t.TempDir(), "bundle")
	if err := mustLoad(t, fixture(t, "deck", base, "")).Write(out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("config.yaml:\n%q\nwant:\n%q", got, want)
	}
}
