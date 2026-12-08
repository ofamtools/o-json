package values

// FirstAt resolves a path with wildcard steps using the first successful match
// in document order. A present null is a match.
func (p Path) FirstAt(root Value) (Value, bool) {
	return firstAt(root, p, 0)
}

func firstAt(root Value, path Path, depth int) (Value, bool) {
	step, ok := path.At(depth)
	if !ok {
		return root, true
	}
	if !step.IsWildcard() {
		child, found := root.At(step)
		if !found {
			return Value{}, false
		}
		return firstAt(child, path, depth+1)
	}
	if root.Kind() == ArrayKind {
		children := root.Children()
		for i := range children.ItemCount() {
			child, _ := children.At(i)
			if value, found := firstAt(child.Value(), path, depth+1); found {
				return value, true
			}
		}
	}
	return Value{}, false
}
