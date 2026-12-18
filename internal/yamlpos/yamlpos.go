// Package yamlpos finds the lines of nodes in a YAML document, so that findings can point to them.
package yamlpos

import (
	"bytes"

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
	if i == nil || i.root == nil {
		return 0
	}

	node := i.root
	line := 0

	for _, element := range path {
		node = resolveAlias(node)

		next, nextLine := child(node, element)
		if next == nil {
			return line
		}

		node = next
		line = nextLine
	}

	if len(path) == 0 {
		return node.Line
	}

	return line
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
