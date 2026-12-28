package main

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// digest is the digest of a referenced component version as stored in the component constructor.
type digest struct {
	HashAlgorithm          string `json:"hashAlgorithm"`
	NormalisationAlgorithm string `json:"normalisationAlgorithm"`
	Value                  string `json:"value"`
}

// withoutDigests returns the constructor with the digest removed from every component reference.
// The result is only used to let OCM calculate the digests, so its formatting does not matter.
func withoutDigests(constructor []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(constructor, &doc); err != nil {
		return nil, fmt.Errorf("parse constructor: %w", err)
	}

	for _, ref := range componentReferences(&doc) {
		removeKey(ref, "digest")
	}

	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, fmt.Errorf("render constructor: %w", err)
	}
	return out.Bytes(), nil
}

// withDigests returns the constructor with the given digests (by reference name) set on all component references.
//
// The constructor is edited line-wise: yaml.v3 does not preserve blank lines or indentation when it writes a file,
// but it knows on which line each node is. So only the lines of the digest blocks are replaced, everything else
// (comments, blank lines, quoting) stays exactly as it was.
func withDigests(constructor []byte, digests map[string]digest) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(constructor, &doc); err != nil {
		return nil, fmt.Errorf("parse constructor: %w", err)
	}

	var edits []edit
	for _, ref := range componentReferences(&doc) {
		name := scalarValue(ref, "name")
		d, ok := digests[name]
		if !ok {
			return nil, fmt.Errorf("no digest calculated for component reference %q", name)
		}

		_, version := findKey(ref, "version")
		if version == nil {
			return nil, fmt.Errorf("component reference %q has no version", name)
		}
		indent := strings.Repeat(" ", ref.Content[0].Column-1)
		block := []string{
			indent + "digest:",
			indent + "  hashAlgorithm: " + d.HashAlgorithm,
			indent + "  normalisationAlgorithm: " + d.NormalisationAlgorithm,
			indent + "  value: " + d.Value,
		}

		if digestKey, digestValue := findKey(ref, "digest"); digestKey != nil {
			// replace the existing digest block
			edits = append(edits, edit{firstLine: digestKey.Line, lastLine: lastLine(digestValue), newLines: block})
		} else {
			// add the digest block right below the version
			edits = append(edits, edit{firstLine: version.Line + 1, lastLine: version.Line, newLines: block})
		}
	}

	return applyEdits(constructor, edits), nil
}

// edit replaces the lines firstLine..lastLine (1-based, inclusive) with newLines.
// If lastLine < firstLine, nothing is replaced and the lines are inserted before firstLine.
type edit struct {
	firstLine, lastLine int
	newLines            []string
}

func applyEdits(content []byte, edits []edit) []byte {
	lines := strings.Split(string(content), "\n")

	// apply from the bottom to the top, so that the line numbers of the remaining edits stay valid
	sort.Slice(edits, func(i, j int) bool { return edits[i].firstLine > edits[j].firstLine })
	for _, e := range edits {
		head := lines[:e.firstLine-1]
		tail := lines[e.lastLine:]
		lines = append(append(append([]string{}, head...), e.newLines...), tail...)
	}

	return []byte(strings.Join(lines, "\n"))
}

// componentReferences returns all entries of 'componentReferences' of all components.
func componentReferences(doc *yaml.Node) []*yaml.Node {
	var refs []*yaml.Node
	_, components := findKey(doc.Content[0], "components")
	if components == nil {
		return nil
	}
	for _, component := range components.Content {
		if _, list := findKey(component, "componentReferences"); list != nil {
			refs = append(refs, list.Content...)
		}
	}
	return refs
}

// findKey returns the key and value node of the given key in a mapping node, or nil, nil.
func findKey(mapping *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i], mapping.Content[i+1]
		}
	}
	return nil, nil
}

func scalarValue(mapping *yaml.Node, key string) string {
	if _, value := findKey(mapping, key); value != nil {
		return value.Value
	}
	return ""
}

func removeKey(mapping *yaml.Node, key string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return
		}
	}
}

// lastLine returns the last line the node (including its children) occupies.
func lastLine(node *yaml.Node) int {
	last := node.Line
	for _, child := range node.Content {
		if l := lastLine(child); l > last {
			last = l
		}
	}
	return last
}
