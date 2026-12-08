package values

// PathMapping describes an explicitly surviving source coordinate.
type PathMapping struct {
	From Path
	To   Path
}

// PathMap provides immutable exact mappings of source paths.
type PathMap struct {
	forward map[string]PathMapping
	inverse map[string]Path
}

func NewPathMap(mappings []PathMapping) PathMap {
	forward := make(map[string]PathMapping, len(mappings))
	for _, mapping := range mappings {
		forward[mapping.From.String()] = mapping
	}
	return PathMap{forward: forward, inverse: invertPaths(forward)}
}

func invertPaths(forward map[string]PathMapping) map[string]Path {
	inverse := make(map[string]Path, len(forward))
	ambiguous := make(map[string]bool)
	for _, mapping := range forward {
		key := mapping.To.String()
		if ambiguous[key] {
			continue
		}
		if _, exists := inverse[key]; exists {
			delete(inverse, key)
			ambiguous[key] = true
		} else {
			inverse[key] = mapping.From
		}
	}
	return inverse
}

func (m PathMap) Lookup(path Path) (Path, bool) {
	mapping, ok := m.forward[path.String()]
	return mapping.To, ok
}

// Inverse returns the unique proven source of an exact destination path.
func (m PathMap) Inverse(path Path) (Path, bool) {
	source, ok := m.inverse[path.String()]
	return source, ok
}

type ChangeInput struct {
	Base  Revision
	Value Value
	Remap PathMap
}

// Change carries a candidate value and proven path mappings for its base revision.
type Change struct {
	data ChangeInput
}

func NewChange(input ChangeInput) Change { return Change{data: input} }
func (c Change) Base() Revision          { return c.data.Base }
func (c Change) Value() Value            { return c.data.Value }
func (c Change) Remap(path Path) (Path, bool) {
	return c.data.Remap.Lookup(path)
}

func (c Change) InverseRemap(path Path) (Path, bool) {
	return c.data.Remap.Inverse(path)
}
