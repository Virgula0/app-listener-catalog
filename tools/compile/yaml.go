package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"
)

var decimal = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)

// readYAML reads path's one document as maps, lists, strings, booleans and integers. What YAML would
// guess, merge or repeat is refused, so a file means what it reads like: no anchor, alias, merge key,
// tag, duplicate key, null, float or date.
func readYAML(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := parseYAML(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

func parseYAML(data []byte) (any, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one document")
	}
	return plain(doc.Content[0])
}

func plain(n *yaml.Node) (any, error) {
	refuse := func(what string) (any, error) { return nil, fmt.Errorf("line %d: %s", n.Line, what) }
	switch {
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		return refuse("anchors and aliases are not allowed")
	case n.Style&yaml.TaggedStyle != 0:
		return refuse("tags are not allowed")
	}
	switch n.Kind {
	case yaml.MappingNode:
		return plainMap(n)
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := plain(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	switch {
	case n.Tag == "!!str":
		return n.Value, nil
	case n.Tag == "!!bool" && (n.Value == "true" || n.Value == "false"):
		return n.Value == "true", nil
	case n.Tag == "!!int" && decimal.MatchString(n.Value):
		return strconv.Atoi(n.Value)
	}
	return refuse(fmt.Sprintf("%q is read as %s: quote it", n.Value, n.Tag))
}

func plainMap(n *yaml.Node) (any, error) {
	out := make(map[string]any, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		k, err := plain(n.Content[i])
		if err != nil {
			return nil, err
		}
		key, ok := k.(string)
		if !ok {
			return nil, fmt.Errorf("line %d: key %v is not a string: quote it", n.Content[i].Line, k)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("line %d: duplicate key %q", n.Content[i].Line, key)
		}
		if out[key], err = plain(n.Content[i+1]); err != nil {
			return nil, err
		}
	}
	return out, nil
}
