// Command compile turns the catalog's YAML source into the one flat catalog.json app-listener reads.
// It checks only what the source adds (strict YAML, shared sets): the policy rules are
// app-listener's, applied to the JSON at every load.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

type catalog struct {
	Version       string           `json:"version"`
	MinApp        string           `json:"min_app,omitempty"`
	MinPrerelease string           `json:"min_prerelease,omitempty"`
	Entries       []map[string]any `json:"entries"`
}

type sets struct {
	whitelists  map[string]any
	launchRules map[string][]any
}

func main() {
	out := flag.String("o", "", "write the JSON to this file (default: stdout)")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: compile [-o catalog.json] <catalog repository>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *out); err != nil {
		fmt.Fprintln(os.Stderr, "compile:", err)
		os.Exit(1)
	}
}

func run(dir, out string) error {
	data, err := compile(dir)
	if err != nil {
		return err
	}
	if out == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(out, data, 0o644)
}

// compile returns dir's catalog as JSON: the same source always gives the same bytes.
func compile(dir string) ([]byte, error) {
	c, files, err := readRoot(filepath.Join(dir, "catalog.yaml"))
	if err != nil {
		return nil, err
	}
	s, err := readSets(filepath.Join(dir, "sets.yaml"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		path := filepath.Join(dir, "entries", f+".yaml")
		v, err := readYAML(path)
		if err != nil {
			return nil, err
		}
		list, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: not a list of entries", path)
		}
		for i, item := range list {
			e, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s: entry %d is not a map", path, i+1)
			}
			if err := s.expand(e); err != nil {
				return nil, fmt.Errorf("%s: %v: %w", path, e["id"], err)
			}
			c.Entries = append(c.Entries, e)
		}
	}
	if err := checkAllListed(dir, files); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	err = enc.Encode(c)
	return b.Bytes(), err
}

func readRoot(path string) (c *catalog, files []string, err error) {
	v, err := readYAML(path)
	if err != nil {
		return nil, nil, err
	}
	m, _ := v.(map[string]any)
	c = &catalog{}
	for key, field := range map[string]*string{"version": &c.Version, "min_app": &c.MinApp, "min_prerelease": &c.MinPrerelease} {
		item, set := m[key]
		if *field, _ = item.(string); set && *field == "" {
			return nil, nil, fmt.Errorf("%s: %s is not a string", path, key)
		}
		delete(m, key)
	}
	list, _ := m["files"].([]any)
	if c.Version == "" || len(list) == 0 || len(m) != 1 {
		return nil, nil, fmt.Errorf("%s: wants a version, the entry files and optionally min_app and min_prerelease", path)
	}
	for _, f := range list {
		name, ok := f.(string)
		if !ok || name != filepath.Base(name) {
			return nil, nil, fmt.Errorf("%s: %v is not a file name", path, f)
		}
		files = append(files, name)
	}
	return c, files, nil
}

// checkAllListed refuses an entry file catalog.yaml forgot: its apps would silently lose protection.
func checkAllListed(dir string, files []string) error {
	listed := map[string]bool{}
	for _, f := range files {
		if listed[f] {
			return fmt.Errorf("catalog.yaml lists %s twice", f)
		}
		listed[f] = true
	}
	found, err := os.ReadDir(filepath.Join(dir, "entries"))
	if err != nil {
		return err
	}
	for _, f := range found {
		if name, yml := strings.CutSuffix(f.Name(), ".yaml"); !yml || !listed[name] {
			return fmt.Errorf("entries/%s is not listed in catalog.yaml", f.Name())
		}
	}
	return nil
}

// readSets reads the shared sets in file order: a launch rule set may use only those above it, so
// none can use itself.
func readSets(path string) (*sets, error) {
	v, err := readYAML(path)
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	wl, okW := m["whitelists"].(map[string]any)
	rules, okR := m["launch_rules"].(map[string]any)
	if !okW || !okR || len(m) != 2 {
		return nil, fmt.Errorf("%s: wants whitelists and launch_rules, nothing else", path)
	}
	order, err := keyOrder(path, "launch_rules")
	if err != nil {
		return nil, err
	}
	s := &sets{whitelists: wl, launchRules: map[string][]any{}}
	for _, name := range order {
		if s.launchRules[name], err = s.rules(rules[name]); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", path, name, err)
		}
	}
	return s, nil
}

func keyOrder(path, key string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	n := doc[key]
	names := make([]string, 0, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		names = append(names, n.Content[i].Value)
	}
	return names, nil
}

// expand replaces e's whitelist_use and {use: ...} launch rules with the sets they name.
func (s *sets) expand(e map[string]any) error {
	if use, ok := e["whitelist_use"]; ok {
		delete(e, "whitelist_use")
		if err := s.useWhitelists(e, use); err != nil {
			return err
		}
	}
	v, ok := e["launch_rules"]
	if !ok {
		return nil
	}
	byName, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("launch_rules is not a map")
	}
	for bin, list := range byName {
		out, err := s.rules(list)
		if err != nil {
			return fmt.Errorf("launch_rules of %s: %w", bin, err)
		}
		byName[bin] = out
	}
	return nil
}

func (s *sets) useWhitelists(e map[string]any, use any) error {
	names, ok := use.([]any)
	if !ok {
		return fmt.Errorf("whitelist_use is not a list")
	}
	merged := map[string]any{}
	if own, has := e["whitelist"]; has {
		m, ok := own.(map[string]any)
		if !ok {
			return fmt.Errorf("whitelist is not a map")
		}
		merged = m
	}
	for _, n := range names {
		name, _ := n.(string)
		set, ok := s.whitelists[name].(map[string]any)
		if !ok {
			return fmt.Errorf("no whitelist set %v", n)
		}
		for path, events := range set {
			if _, dup := merged[path]; dup {
				return fmt.Errorf("%s is whitelisted twice (set %s)", path, name)
			}
			merged[path] = events
		}
	}
	e["whitelist"] = merged
	return nil
}

func (s *sets) rules(v any) ([]any, error) {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("not a list of rules")
	}
	var out []any
	for _, r := range list {
		rule, ok := r.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("rule %v is not a map", r)
		}
		use, ok := rule["use"]
		if !ok {
			out = append(out, rule)
			continue
		}
		name, _ := use.(string)
		set, known := s.launchRules[name]
		if !known || len(rule) != 1 {
			return nil, fmt.Errorf("%v: no launch rule set of that name above it, or more keys beside use", rule)
		}
		out = append(out, set...)
	}
	return out, nil
}
