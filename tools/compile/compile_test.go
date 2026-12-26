package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseYAMLRefuses(t *testing.T) {
	for name, src := range map[string]string{
		"anchor":         "a: &x [1]\n",
		"alias":          "a: &x [1]\nb: *x\n",
		"merge key":      "a: &x {b: c}\nd:\n  <<: *x\n",
		"tag":            "a: !!str 1\n",
		"custom tag":     "a: !run x\n",
		"duplicate key":  "a: b\na: c\n",
		"null":           "a:\n",
		"tilde":          "a: ~\n",
		"float":          "a: 1.5\n",
		"date":           "a: 2026-12-26\n",
		"hex":            "a: 0x10\n",
		"octal":          "a: 010\n",
		"capital bool":   "a: True\n",
		"number key":     "1: a\n",
		"two documents":  "a: b\n---\na: c\n",
		"bare home path": "a: %HOME%/x\n",
		"empty":          "",
	} {
		if v, err := parseYAML([]byte(src)); err == nil {
			t.Errorf("%s: read as %#v", name, v)
		}
	}
}

// tree is a one-entry catalog with files replaced ("" removes one).
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		"catalog.yaml": "version: 1.0.0\nfiles: [a]\n",
		"sets.yaml": "whitelists:\n  w: {/usr/bin/w: [READ]}\nlaunch_rules:\n  home: [{env: HOME}]\n" +
			"  more: [{use: home}, {env: X}]\n",
		"entries/a.yaml": "- id: a\n  whitelist_use: [w]\n  launch_rules: {w: [{use: more}, {env: Y}]}\n",
	}
	for f, text := range files {
		all[f] = text
	}
	if err := os.Mkdir(filepath.Join(dir, "entries"), 0o755); err != nil {
		t.Fatal(err)
	}
	for f, text := range all {
		if text == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCompileExpandsSets(t *testing.T) {
	got, err := compile(tree(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":"1.0.0","entries":[{"id":"a","launch_rules":{"w":[{"env":"HOME"},{"env":"X"},{"env":"Y"}]},` +
		`"whitelist":{"/usr/bin/w":["READ"]}}]}`
	if flat := strings.NewReplacer("\n", "", " ", "").Replace(string(got)); flat != want {
		t.Errorf("got  %s\nwant %s", flat, want)
	}
}

func TestCompileKeepsRequirements(t *testing.T) {
	got, err := compile(tree(t, map[string]string{"catalog.yaml": "version: 1.2.0\nmin_app: 0.5.0\n" +
		"min_prerelease: 20261228-000000\nfiles: [a]\n"}))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":"1.2.0","min_app":"0.5.0","min_prerelease":"20261228-000000","entries":`
	if flat := strings.NewReplacer("\n", "", " ", "").Replace(string(got)); !strings.HasPrefix(flat, want) {
		t.Errorf("got %s", flat)
	}
}

func TestCompileRefuses(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"unlisted file":     {"entries/b.yaml": "- id: b\n"},
		"missing file":      {"entries/a.yaml": ""},
		"path as file":      {"catalog.yaml": "version: 1.0.0\nfiles: [../a]\n"},
		"unknown root key":  {"catalog.yaml": "version: 1.0.0\nfiles: [a]\nx: y\n"},
		"number as min_app": {"catalog.yaml": "version: 1.0.0\nmin_app: 5\nfiles: [a]\n"},
		"unknown rule set":  {"entries/a.yaml": "- id: a\n  launch_rules: {w: [{use: nope}]}\n"},
		"use beside a rule": {"entries/a.yaml": "- id: a\n  launch_rules: {w: [{use: home, env: X}]}\n"},
		"unknown whitelist": {"entries/a.yaml": "- id: a\n  whitelist_use: [nope]\n"},
		"line in both":      {"entries/a.yaml": "- id: a\n  whitelist_use: [w]\n  whitelist: {/usr/bin/w: [WRITE]}\n"},
		"set uses itself":   {"sets.yaml": "whitelists: {}\nlaunch_rules:\n  home: [{use: home}]\n"},
		"set uses a later one": {"sets.yaml": "whitelists: {}\nlaunch_rules:\n  a: [{use: b}]\n" +
			"  b: [{env: X}]\n"},
	} {
		if out, err := compile(tree(t, files)); err == nil {
			t.Errorf("%s: compiled to %s", name, out)
		}
	}
}

func TestCompileRepository(t *testing.T) {
	a, err := compile("../..")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := compile("../.."); !bytes.Equal(a, b) {
		t.Error("two runs differ")
	}
}
