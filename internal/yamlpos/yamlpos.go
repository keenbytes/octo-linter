// Package yamlpos finds the lines of nodes in a YAML document, so that findings can point to them.
package yamlpos

import (
	"bytes"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Index holds a parsed YAML document and finds lines of its nodes.
type Index struct {
	root *yaml.Node
}

// Parse parses a YAML document. It returns nil when the document cannot be parsed, and all lookups on
// a nil Index return 0.
func Parse(raw []byte) *Index {
	var doc yaml.Node

	err := yaml.Unmarshal(raw, &doc)
	if err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil
	}

	return &Index{root: doc.Content[0]}
}

// Line returns the line (counted from 1) of the node at the path. Elements of the path are mapping
// keys (string) or sequence indices (int), e.g. Line("jobs", "build", "steps", 2, "run"). For a mapping
// key it is the line of the key. When only a part of the path exists, it returns the line of the
// deepest node found, e.g. of the step when the step has no 'run'. It returns 0 when the first element
// does not exist.
func (i *Index) Line(path ...any) int {
	_, line, _ := i.find(path)

	return line
}

// LineInValue returns the line of a byte offset in the scalar value at the path, e.g. of a match in a 'run'
// script. In a literal block scalar ('|'), which keeps the lines of the value, the line is exact. In other
// styles, which can join lines, it is the line where the value starts. When the path does not lead to a
// scalar, it works as Line.
func (i *Index) LineInValue(offset int, path ...any) int {
	node, line, complete := i.find(path)
	if !complete || node.Kind != yaml.ScalarNode {
		return line
	}

	if node.Style&yaml.LiteralStyle == 0 {
		return node.Line
	}

	// The line break at the end of the value does not start another line.
	value := strings.TrimSuffix(node.Value, "\n")
	offset = min(max(offset, 0), len(value))

	// The value of a block scalar starts on the line after its indicator.
	return node.Line + 1 + strings.Count(value[:offset], "\n")
}

// find returns the node at the path, the line of the deepest node found and whether the whole path was
// found. For a mapping key the line is the line of the key.
func (i *Index) find(path []any) (*yaml.Node, int, bool) {
	if i == nil || i.root == nil {
		return nil, 0, false
	}

	node := resolveAlias(i.root)
	line := 0

	if len(path) == 0 {
		return node, node.Line, true
	}

	for _, element := range path {
		next, nextLine := child(node, element)
		if next == nil {
			return node, line, false
		}

		node = resolveAlias(next)
		line = nextLine
	}

	return node, line, true
}

func child(node *yaml.Node, element any) (*yaml.Node, int) {
	switch key := element.(type) {
	case string:
		if node.Kind != yaml.MappingNode {
			return nil, 0
		}

		for idx := 0; idx+1 < len(node.Content); idx += 2 {
			if node.Content[idx].Value == key {
				return node.Content[idx+1], node.Content[idx].Line
			}
		}
	case int:
		if node.Kind != yaml.SequenceNode || key < 0 || key >= len(node.Content) {
			return nil, 0
		}

		return node.Content[key], node.Content[key].Line
	}

	return nil, 0
}

func resolveAlias(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}

	return node
}

// LineAtOffset returns the line (counted from 1) of a byte offset in raw, e.g. of a regular expression
// match. It returns 0 for an offset outside raw.
func LineAtOffset(raw []byte, offset int) int {
	if offset < 0 || offset > len(raw) {
		return 0
	}

	return bytes.Count(raw[:offset], []byte("\n")) + 1
}

// Match is a match of a regular expression: its groups, as returned by regexp.Regexp.FindSubmatch, and the
// line it starts on.
type Match struct {
	Groups [][]byte
	Line   int
}

// FindAll returns all matches of a regular expression in raw, with their lines.
func FindAll(re *regexp.Regexp, raw []byte) []Match {
	indices := re.FindAllSubmatchIndex(raw, -1)
	matches := make([]Match, 0, len(indices))

	for _, index := range indices {
		groups := make([][]byte, len(index)/2) //nolint:mnd
		for group := range groups {
			if index[2*group] >= 0 {
				groups[group] = raw[index[2*group]:index[2*group+1]]
			}
		}

		matches = append(matches, Match{Groups: groups, Line: LineAtOffset(raw, index[0])})
	}

	return matches
}
