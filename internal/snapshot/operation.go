// An operation read uses the original published sources. The UI model omits some
// OpenAPI fields and bounds schema depth for display.
package snapshot

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

type operationSource struct {
	bundle    Bundle
	documents map[string]any
	refs      map[string]any
}

// OpenAPI keys and date examples are JSON strings. Preserve their spelling
// before YAML decoding can coerce them to integers or time.Time.
func preserveJSONStrings(n *yaml.Node) {
	if n.ShortTag() == "!!timestamp" {
		n.Tag = "!!str"
	}
	for i, child := range n.Content {
		if n.Kind == yaml.MappingNode && i%2 == 0 && child.Kind == yaml.ScalarNode && child.ShortTag() != "!!merge" {
			child.Tag = "!!str"
		}
		preserveJSONStrings(child)
	}
}
func (s *operationSource) document(file string) (any, error) {
	if doc, ok := s.documents[file]; ok {
		return doc, nil
	}
	raw, ok := s.bundle.Files[file]
	if !ok {
		return nil, fmt.Errorf("missing source %s", file)
	}
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &n); err != nil {
		return nil, err
	}
	preserveJSONStrings(&n)
	var doc any
	if err := n.Decode(&doc); err != nil {
		return nil, err
	}
	s.documents[file] = doc
	return doc, nil
}
func (s *operationSource) resolve(from, ref string) (file, key string, value any, err error) {
	u, err := url.Parse(ref)
	if err != nil {
		return "", "", nil, err
	}
	file = from
	if u.Path != "" {
		file = path.Join(path.Dir(from), u.Path)
	}
	value, err = s.document(file)
	if err != nil {
		return "", "", nil, err
	}
	key = (&url.URL{Path: file, Fragment: u.Fragment}).String()
	if u.Fragment == "" {
		return file, key, value, nil
	}
	if strings.HasPrefix(u.Fragment, "/") {
		for _, part := range strings.Split(u.Fragment[1:], "/") {
			name := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			switch node := value.(type) {
			case map[string]any:
				value = node[name]
			case []any:
				i, e := strconv.Atoi(name)
				if e == nil && i >= 0 && i < len(node) {
					value = node[i]
				} else {
					value = nil
				}
			default:
				value = nil
			}
			if value == nil {
				return "", "", nil, fmt.Errorf("missing reference %s", key)
			}
		}
	} else {
		value = findAnchor(value, u.Fragment)
		if value == nil {
			return "", "", nil, fmt.Errorf("missing anchor %s", key)
		}
	}
	return file, key, value, nil
}
func findAnchor(value any, name string) any {
	switch x := value.(type) {
	case map[string]any:
		if x["$anchor"] == name || x["$dynamicAnchor"] == name {
			return x
		}
		for _, child := range x {
			if match := findAnchor(child, name); match != nil {
				return match
			}
		}
	case []any:
		for _, child := range x {
			if match := findAnchor(child, name); match != nil {
				return match
			}
		}
	}
	return nil
}
func (s *operationSource) collect(ctx context.Context, file string, value any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch x := value.(type) {
	case map[string]any:
		for k, v := range x {
			if ref, ok := v.(string); ok && (k == "$ref" || k == "$dynamicRef") {
				target, key, node, err := s.resolve(file, ref)
				if err != nil {
					return err
				}
				if _, seen := s.refs[key]; !seen {
					s.refs[key] = node
					if err = s.collect(ctx, target, node); err != nil {
						return err
					}
				}
			} else if err := s.collect(ctx, file, v); err != nil {
				return err
			}
		}
	case []any:
		for _, v := range x {
			if err := s.collect(ctx, file, v); err != nil {
				return err
			}
		}
	}
	return nil
}

type sourceField struct {
	File  string `json:"file"`
	Value any    `json:"value"`
}
type Operation struct {
	File            string                 `json:"file"`
	Definition      any                    `json:"definition"`
	PathParameters  *sourceField           `json:"pathParameters,omitempty"`
	Servers         *sourceField           `json:"servers,omitempty"`
	Security        *sourceField           `json:"security,omitempty"`
	SecuritySchemes map[string]sourceField `json:"securitySchemes,omitempty"`
	References      map[string]any         `json:"references,omitempty"`
}

// Operation returns an original operation and the transitive closure of its
// references. Reference keys are relative to the snapshot root. Nested refs
// resolve relative to the file containing their definition.
func (b Bundle) Operation(ctx context.Context, method, route string) (Operation, error) {
	s := operationSource{bundle: b, documents: map[string]any{}, refs: map[string]any{}}
	out := Operation{References: s.refs}
	doc, err := s.document(b.Entry)
	if err != nil {
		return out, err
	}
	root, _ := doc.(map[string]any)
	paths, _ := root["paths"].(map[string]any)
	item, _ := paths[route].(map[string]any)
	file := b.Entry
	// A path item can itself be a reference. Sibling fields defined closer to
	// the root retain their original file for relative parameter references.
	fields := map[string]sourceField{}
	visited := map[string]bool{}
	for item != nil {
		for k, v := range item {
			if _, ok := fields[k]; !ok {
				fields[k] = sourceField{file, v}
			}
		}
		ref, ok := item["$ref"].(string)
		if !ok {
			break
		}
		dest, key, target, err := s.resolve(file, ref)
		if err != nil {
			return out, err
		}
		if visited[key] {
			return out, fmt.Errorf("circular path item reference: %s", key)
		}
		visited[key] = true
		file = dest
		item, _ = target.(map[string]any)
	}
	selected := fields[strings.ToLower(method)]
	op, ok := selected.Value.(map[string]any)
	if !ok {
		return out, fmt.Errorf("missing operation %s %s", method, route)
	}
	out.File, out.Definition = selected.File, op
	if err := s.collect(ctx, selected.File, op); err != nil {
		return out, err
	}
	inherited := func(key string, allowPath bool) *sourceField {
		if v, ok := op[key]; ok {
			return &sourceField{selected.File, v}
		}
		if f, ok := fields[key]; allowPath && ok {
			return &f
		}
		if v, ok := root[key]; ok {
			return &sourceField{b.Entry, v}
		}
		return nil
	}
	if f, ok := fields["parameters"]; ok {
		out.PathParameters = &f
	}
	out.Servers = inherited("servers", true)
	out.Security = inherited("security", false)
	for _, field := range []*sourceField{out.PathParameters, out.Servers, out.Security} {
		if field != nil {
			if err := s.collect(ctx, field.File, field.Value); err != nil {
				return out, err
			}
		}
	}
	if out.Security != nil {
		components, _ := root["components"].(map[string]any)
		schemes, _ := components["securitySchemes"].(map[string]any)
		requirements, _ := out.Security.Value.([]any)
		out.SecuritySchemes = map[string]sourceField{}
		for _, v := range requirements {
			req, _ := v.(map[string]any)
			for k := range req {
				if definition, ok := schemes[k]; ok {
					out.SecuritySchemes[k] = sourceField{b.Entry, definition}
					if err := s.collect(ctx, b.Entry, definition); err != nil {
						return out, err
					}
				}
			}
		}
	}
	return out, nil
}
