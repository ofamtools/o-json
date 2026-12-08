package main

import "ofam.dev/o-json/subsystems/values"

func (a *App) sourcePathForDisplay(b *Buffer, display Path) (Path, bool) {
	u := a.uis[b.ID]
	if a.queryProjection(b) {
		return nil, false
	}
	path := workspacePath(display)
	for i := len(u.displayChanges) - 1; i >= 0; i-- {
		var ok bool
		path, ok = inversePath(u.displayChanges[i], path)
		if !ok {
			return nil, false
		}
	}
	path, ok := inversePath(u.previewChange, path)
	_, exists := AtPath(b.Value, appPath(path))
	return appPath(path), ok && exists
}

func (a *App) displayPathForSource(b *Buffer, source Path) (Path, bool) {
	u := a.uis[b.ID]
	if a.queryProjection(b) {
		return nil, false
	}
	path, ok := forwardPath(u.previewChange, workspacePath(source))
	if !ok {
		return nil, false
	}
	for _, change := range u.displayChanges {
		path, ok = forwardPath(change, path)
		if !ok {
			return nil, false
		}
	}
	result := appPath(path)
	_, exists := AtPath(u.disp, result)
	return result, exists
}

// Query rows are local to their result until the producer supplies a
// verified source location. Similar JSON content supplies no coordinates.
func (a *App) queryProjection(b *Buffer) bool {
	return a.prompt != nil && a.prompt.kind == "jq" && a.jq.ok && b == a.cur()
}

func inversePath(change *values.Change, path values.Path) (values.Path, bool) {
	if change == nil {
		return path, true
	}
	return change.InverseRemap(path)
}

func forwardPath(change *values.Change, path values.Path) (values.Path, bool) {
	if change == nil {
		return path, true
	}
	return change.Remap(path)
}

// Reveal can follow a visible ancestor without changing the source anchor.
func (a *App) visibleDataPath(b *Buffer, source Path) (Path, bool) {
	for i := len(source); i >= 0; i-- {
		path, ok := a.displayPathForSource(b, source[:i])
		if !ok {
			continue
		}
		value, _ := AtPath(a.uis[b.ID].disp, path)
		if i == len(source) || childCount(value) > 0 {
			return path, true
		}
	}
	return nil, false
}
