package project

import (
	"regexp"

	"go.yaml.in/yaml/v3"
)

// Defaults is an entry's configs/<entry>/defaults.yml, read with go.yaml.in/yaml/v3.
type Defaults struct {
	Entry string
	Path  string
	Root  *yaml.Node
	Err   error
}

// Setting is a scalar of a config file, or a top-level section name, with its line.
type Setting struct {
	Value string
	Line  int
}

var interpolation = regexp.MustCompile(`^\$\{[A-Za-z_][A-Za-z0-9_]*(?::(.*))?\}$`)

// Default returns the value the setting has when no environment variable overrides it.
func (s Setting) Default() string {
	if m := interpolation.FindStringSubmatch(s.Value); m != nil {
		return m[1]
	}
	return s.Value
}

// ParseDefaults reads a defaults.yml file.
func ParseDefaults(path string, src []byte) Defaults {
	c := Defaults{Path: path}
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		c.Err = err
		return c
	}
	if len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		c.Root = doc.Content[0]
	}
	return c
}

// Sections returns the top-level keys in file order.
func (c Defaults) Sections() []Setting {
	if c.Root == nil {
		return nil
	}
	var out []Setting
	for i := 0; i+1 < len(c.Root.Content); i += 2 {
		out = append(out, Setting{Value: c.Root.Content[i].Value, Line: c.Root.Content[i].Line})
	}
	return out
}

// Has reports whether the path of keys names a value of any kind.
func (c Defaults) Has(keys ...string) bool {
	return c.node(keys) != nil
}

// Lookup returns the scalar at the path of keys.
func (c Defaults) Lookup(keys ...string) (Setting, bool) {
	n := c.node(keys)
	if n == nil || n.Kind != yaml.ScalarNode {
		return Setting{}, false
	}
	return Setting{Value: n.Value, Line: n.Line}, true
}

// Values returns the scalars of the sequence at the path of keys, or the scalar there.
func (c Defaults) Values(keys ...string) []Setting {
	n := c.node(keys)
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		return []Setting{{Value: n.Value, Line: n.Line}}
	}
	var out []Setting
	for _, item := range n.Content {
		if item.Kind == yaml.ScalarNode {
			out = append(out, Setting{Value: item.Value, Line: item.Line})
		}
	}
	return out
}

func (c Defaults) node(keys []string) *yaml.Node {
	n := c.Root
	for _, k := range keys {
		if n == nil || n.Kind != yaml.MappingNode {
			return nil
		}
		var next *yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == k {
				next = n.Content[i+1]
				break
			}
		}
		n = next
	}
	return n
}
