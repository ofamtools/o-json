package main

import (
	"fmt"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/picker"
	"slices"
	"strings"
)

// parentScope strips a trailing wildcard array step so scoped operations on
// elements of an array (orders[]) target the array itself (orders), keeping
// synthesized jq clean and matching eachRow semantics.
func parentScope(parent Path) Path {
	if len(parent) > 0 && isWildPart(parent[len(parent)-1]) {
		return slices.Clone(parent[:len(parent)-1])
	}
	return slices.Clone(parent)
}

// fieldCtx names the focused field: the array (or object) holding it and
// its name relative to the elements.
func (a *App) fieldCtx() (Path, string, bool) {
	b := a.cur()
	p := a.curUI().focus
	if a.focusScope() == scopeTree {
		var ok bool
		if p, ok = a.treePath(); !ok {
			return nil, "", false
		}
	} else if w := a.active(); a.focusScope() == viewScopes[viewTable] {
		rel, root := a.relation(w, b)
		_, col := a.tablePosFor(w, b, root, rel.Columns)
		if col < 0 {
			return root, "", false
		}
		return root, rel.Columns[col], true
	}
	for k := len(p) - 1; k >= 0; k-- {
		if p[k].Array || p[k].Indexed {
			return p[:k], columnName(p[k+1:]), k+1 < len(p)
		}
	}
	if len(p) == 0 {
		return Path{}, "", false
	}
	return p[:len(p)-1], columnName(p[len(p)-1:]), true
}

// ownerFieldCtx names the immediate owning object (or array of objects) and
// literal key of the focused field, so rename and drop work at any nesting
// depth (e.g. orders[].customer.email -> scope orders[].customer, field email).
func (a *App) ownerFieldCtx() (Path, string, bool) {
	if a.focusScope() == viewScopes[viewTable] {
		return a.fieldCtx()
	}
	var p Path
	if a.focusScope() == scopeTree {
		var ok bool
		if p, ok = a.treePath(); !ok {
			return nil, "", false
		}
	} else {
		p = a.curUI().focus
	}
	if len(p) == 0 || !isKeyPart(p[len(p)-1]) {
		return nil, "", false
	}
	return parentScope(p[:len(p)-1]), p[len(p)-1].Key, true
}

func (a *App) shape(s core.State, c core.Command) (core.State, []core.Effect) {
	if c.ID == "shape.entries" {
		target := a.curUI().focus
		if a.focusScope() == scopeTree {
			target, _ = a.treePath()
		}
		if x, _ := AtPath(a.display(a.cur()), target); childCount(x) == 0 || isList(x) {
			if len(target) > 0 {
				target = target[:len(target)-1]
			}
		}
		if x, _ := AtPath(a.display(a.cur()), target); func() bool { _, obj := x.(Object); return !obj }() {
			a.warn("E turns an object into rows: focus an object (" + target.String() + " is not one)")
			return s, nil
		}
		// The key column is named in a prompt, prefilled with "key".
		a.openPrompt("entries", "entries of "+target.String()+" · key column name", "key", target, "")
		return s, nil
	}
	if c.ID == "column.drop" || c.ID == "column.rename" {
		root, field, ok := a.ownerFieldCtx()
		if !ok {
			a.warn("focus a field first (a column in the table, a field in the tree)")
			return s, nil
		}
		if c.ID == "column.drop" {
			a.applyAt(root, Operation{Kind: "drop", Field: field})
		} else {
			a.openPrompt("rename", "rename "+field+" to", field, root, field)
		}
		return s, nil
	}
	root, field, ok := a.fieldCtx()
	if !ok {
		a.warn("focus a field first (a column in the table, a field in the tree)")
		return s, nil
	}
	switch c.ID {
	case "shape.keyby":
		a.applyAt(root, Operation{Kind: "array-object", Field: field})
	case "shape.group":
		a.applyAt(root, Operation{Kind: "group", Field: field, Name: "rows"})
	}
	return s, nil
}

// activeTargets returns the Space-marked schema paths if any, else the single
// focused schema path from either the structure tree or the active data view.
func (a *App) activeTargets() []Path {
	u := a.curUI()
	if len(u.sel) > 0 {
		return slices.Clone(u.sel)
	}
	if a.focusScope() == scopeTree {
		if p, ok := a.treePath(); ok {
			return []Path{p}
		}
		return nil
	}
	return []Path{wildPath(u.focus)}
}

// shapeHoist (<) lifts focused/marked fields up one level into their parent
// object, or splats an object node's keys directly into its parent object.
func (a *App) shapeHoist(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	u := a.bufUI(b)
	v := a.preview(b)
	sch := InferSchema(v)
	targets := a.activeTargets()
	if len(targets) == 0 {
		a.warn("focus a nested field or object to hoist")
		return s, nil
	}
	type hoistGroup struct {
		scope    Path
		childKey string
		fields   []string
		splat    bool
	}
	var groups []hoistGroup
	byKey := map[string]int{}
	for _, p := range targets {
		if len(p) == 0 || !isKeyPart(p[len(p)-1]) {
			a.warn("hoist needs a field inside a nested object (or an object node to splat)")
			return s, nil
		}
		node := sch.Find(p)
		isObj := node != nil && node.Type == "object"
		if !isObj {
			if val, ok := AtPath(v, p); ok {
				_, isObj = val.(Object)
			}
		}
		if isObj {
			parent := p[:len(p)-1]
			pn := sch.Find(parent)
			if pn == nil || (pn.Type != "object" && pn.Types["object"] == 0) {
				a.warn("cannot splat " + p.String() + ": parent is not an object")
				return s, nil
			}
			sc := parentScope(parent)
			ck := p[len(p)-1].Key
			gk := sc.String() + "\x00" + ck + "\x00splat"
			if _, dup := byKey[gk]; !dup {
				byKey[gk] = len(groups)
				groups = append(groups, hoistGroup{scope: sc, childKey: ck, splat: true})
			}
			continue
		}
		if len(p) < 2 || !isKeyPart(p[len(p)-2]) {
			a.warn("cannot hoist " + p.String() + ": already at top level of its parent object")
			return s, nil
		}
		grand := p[:len(p)-2]
		gn := sch.Find(grand)
		if gn == nil || (gn.Type != "object" && gn.Types["object"] == 0) {
			a.warn("cannot hoist " + p.String() + ": grandparent is not an object")
			return s, nil
		}
		sc := parentScope(grand)
		ck := p[len(p)-2].Key
		fk := p[len(p)-1].Key
		gk := sc.String() + "\x00" + ck
		if idx, exists := byKey[gk]; exists {
			if !slices.Contains(groups[idx].fields, fk) {
				groups[idx].fields = append(groups[idx].fields, fk)
			}
		} else {
			byKey[gk] = len(groups)
			groups = append(groups, hoistGroup{scope: sc, childKey: ck, fields: []string{fk}})
		}
	}
	var steps []Operation
	sim := slices.Clone(b.Pipeline)
	for _, g := range groups {
		op := Operation{Kind: "hoist", Field: g.childKey, Fields: g.fields}
		st := scopedSteps(sim, g.scope, op)
		steps = append(steps, st...)
		sim = append(sim, st...)
	}
	if err := b.ApplySteps(steps...); err != nil {
		a.fail("hoist: " + err.Error())
		return s, nil
	}
	u.sel = nil
	a.touch(b)
	a.follow = true
	a.note("hoist added · u undoes · jq: " + SynthesizeJQ(b.Pipeline))
	return s, nil
}

// shapeNest (>) opens a picker listing existing sibling object keys at the
// same parent level plus "New nested object..." to move focused/marked fields
// into an existing or brand-new child object.
func (a *App) shapeNest(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	v := a.preview(b)
	sch := InferSchema(v)
	targets := a.activeTargets()
	if len(targets) == 0 {
		a.warn("focus or mark fields to nest")
		return s, nil
	}
	var parent Path
	var fields []string
	for i, p := range targets {
		if len(p) == 0 || !isKeyPart(p[len(p)-1]) {
			a.warn("nest needs object field(s) (focus a field in the tree or table)")
			return s, nil
		}
		par := p[:len(p)-1]
		if i == 0 {
			parent = par
		} else if par.String() != parent.String() {
			a.warn("select sibling fields at the same level to nest together")
			return s, nil
		}
		k := p[len(p)-1].Key
		if !slices.Contains(fields, k) {
			fields = append(fields, k)
		}
	}
	pn := sch.Find(parent)
	if pn == nil || (pn.Type != "object" && pn.Types["object"] == 0) {
		a.warn("nest needs fields inside an object")
		return s, nil
	}
	var items []picker.Item
	for _, sib := range pn.Children {
		if (sib.Type == "object" || sib.Types["object"] > 0) && !slices.Contains(fields, sib.Name) {
			items = append(items, picker.Item{
				ID:       "into:" + sib.Name,
				Title:    sib.Name,
				Subtitle: "move " + strings.Join(fields, ", ") + " into existing object " + sib.Name + " {...}",
			})
		}
	}
	items = append(items, picker.Item{
		ID:       "new",
		Title:    "New nested object...",
		Subtitle: "wrap " + strings.Join(fields, ", ") + " under a new key",
	})
	m := picker.New("Nest "+strings.Join(fields, ", ")+" into", items)
	m.Scope, m.Placeholder = "pick", "pick sibling object or type a new key name"
	return openModal(s, modalPick, "pick", &pickModal{kind: "nest", m: m, target: parentScope(parent), fields: fields}), nil
}

// shapeTransfer (M) copies the focused field, Space-marked fields, or focused
// subtree into the other split window's buffer (opening a right-hand scratch
// split if only one window is open), with full u undo in the target buffer.
func (a *App) shapeTransfer(s core.State, c core.Command) (core.State, []core.Effect) {
	srcBuf := a.cur()
	srcUI := a.bufUI(srcBuf)
	srcVal := a.display(srcBuf)
	if srcVal == nil {
		a.warn("nothing to transfer: buffer is empty")
		return s, nil
	}

	var transferred []Field
	var unnamed any
	hasUnnamed := false
	var summary string

	if len(srcUI.sel) > 0 {
		cols := columnNames(srcUI.sel)
		sch := InferSchema(srcVal)
		for i, p := range srcUI.sel {
			var val any
			if hasWild(p) {
				ep := p
				if n := sch.Find(p); n != nil && (n.Type == "array" || n.Types["array"] > 0) {
					ep = p.Child(wildPart)
				}
				val = selectPath(srcVal, ep)
			} else {
				val, _ = AtPath(srcVal, p)
			}
			transferred = append(transferred, Field{Key: cols[i], Value: val})
		}
		summary = fmt.Sprintf("%d field(s) (%s)", len(transferred), strings.Join(cols, ", "))
		srcUI.sel = nil
	} else {
		var p Path
		if a.focusScope() == scopeTree {
			p, _ = a.treePath()
		} else {
			p = srcUI.focus
		}
		sch := InferSchema(srcVal)
		var val any
		if hasWild(p) {
			ep := p
			if n := sch.Find(p); n != nil && (n.Type == "array" || n.Types["array"] > 0) {
				ep = p.Child(wildPart)
			}
			val = selectPath(srcVal, ep)
		} else {
			val, _ = AtPath(srcVal, p)
		}
		key := ""
		for k := len(p) - 1; k >= 0; k-- {
			if isKeyPart(p[k]) {
				key = p[k].Key
				break
			}
		}
		if key != "" && (len(p) == 0 || !p[len(p)-1].Indexed) {
			transferred = []Field{{Key: key, Value: val}}
			summary = key
		} else {
			unnamed, hasUnnamed = val, true
			summary = p.String()
		}
	}

	// Ensure a second window with a distinct target buffer exists.
	var dstWin *window
	var dstBuf *Buffer
	if len(a.wins) < 2 {
		dstBuf = NewScratch()
		dstBuf.Name = "reshaped.json"
		a.ring.Add(dstBuf)
		a.ring.Switch(srcBuf.ID)
		dstWin = newWindow(dstBuf.ID, viewPretty)
		a.wins = append(a.wins, dstWin)
	} else {
		dstWin = a.wins[1-a.win]
		if dstWin.buf == srcBuf.ID {
			dstBuf = NewScratch()
			dstBuf.Name = "reshaped.json"
			a.ring.Add(dstBuf)
			a.ring.Switch(srcBuf.ID)
			dstWin.buf = dstBuf.ID
		} else {
			dstBuf = a.buf(dstWin.buf)
		}
	}

	dstVal := a.preview(dstBuf)
	var merged any
	switch cur := dstVal.(type) {
	case nil:
		if hasUnnamed {
			merged = unnamed
		} else {
			merged = Object(transferred)
		}
	case Object:
		out := append(Object{}, cur...)
		if hasUnnamed {
			if uo, ok := unnamed.(Object); ok {
				for _, f := range uo {
					out = out.set(f.Key, f.Value)
				}
			} else {
				out = out.set("value", unnamed)
			}
		} else {
			for _, f := range transferred {
				out = out.set(f.Key, f.Value)
			}
		}
		merged = out
	case []any:
		out := append([]any{}, cur...)
		if hasUnnamed {
			out = append(out, unnamed)
		} else {
			out = append(out, Object(transferred))
		}
		merged = out
	default:
		out := Object{{"value", cur}}
		if hasUnnamed {
			out = out.set("transferred", unnamed)
		} else {
			for _, f := range transferred {
				out = out.set(f.Key, f.Value)
			}
		}
		merged = out
	}

	formatted, err := FormatJSON(merged, true)
	if err != nil {
		a.fail("transfer: " + err.Error())
		return s, nil
	}
	dstBuf.ReplaceRaw(string(formatted))
	a.touch(dstBuf)
	a.note(fmt.Sprintf("transferred %s to %s · ctrl+w w switches · u undoes", summary, bufName(dstBuf)))
	return s, nil
}

func (a *App) shapeConvert(s core.State, c core.Command) (core.State, []core.Effect) {
	target := a.curUI().focus
	if a.focusScope() == scopeTree {
		target, _ = a.treePath()
	}
	root, field, hasField := a.fieldCtx()
	val, ok := AtPath(a.display(a.cur()), target)
	if !ok {
		target = nil
		val = a.display(a.cur())
	}
	var items []picker.Item
	switch val.(type) {
	case []any:
		if hasField && root.String() == target.String() {
			items = append(items, picker.Item{ID: "keyby", Title: "Key array by " + field, Subtitle: "Array of objects -> object keyed by ." + field})
		} else if hasField {
			items = append(items, picker.Item{ID: "keyby", Title: "Key parent array by " + field, Subtitle: "Array at " + root.String() + " -> object keyed by ." + field})
		}
		items = append(items,
			picker.Item{ID: "wrap-object", Title: "Wrap under object key", Subtitle: `{ "<key>": [...] }`},
			picker.Item{ID: "wrap-array", Title: "Wrap in array", Subtitle: `[ [...] ]`},
		)
	case Object:
		items = append(items,
			picker.Item{ID: "entries", Title: "Entries array", Subtitle: `[{"key": k, ...}] · keep keys as a column`},
			picker.Item{ID: "object-values", Title: "Values array", Subtitle: `[v1, v2, ...] · drop keys`},
			picker.Item{ID: "object-keys", Title: "Keys array", Subtitle: `["k1", "k2", ...] · keys only`},
			picker.Item{ID: "wrap-object", Title: "Wrap under object key", Subtitle: `{ "<key>": {...} }`},
			picker.Item{ID: "wrap-array", Title: "Wrap in array", Subtitle: `[ {...} ]`},
		)
	default:
		if hasField {
			items = append(items, picker.Item{ID: "keyby", Title: "Key array by " + field, Subtitle: "Array at " + root.String() + " -> object keyed by ." + field})
		}
		items = append(items,
			picker.Item{ID: "wrap-object", Title: "Wrap under object key", Subtitle: `{ "<key>": value }`},
			picker.Item{ID: "wrap-array", Title: "Wrap in array", Subtitle: `[ value ]`},
		)
	}
	m := picker.New("Convert "+target.String(), items)
	m.Scope, m.Placeholder = "pick", "choose shape conversion"
	pm := &pickModal{kind: "convert", m: m, target: target}
	if hasField {
		pm.field = field
		pm.paths = []Path{root}
	}
	return openModal(s, modalPick, "pick", pm), nil
}

func isList(v any) bool { _, ok := v.([]any); return ok }
