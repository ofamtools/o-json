package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/constant"
	"go/types"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
)

type stage3JSON struct {
	name  string
	value any
}

type stage3RecordKey struct{ kind, id string }

func (key stage3RecordKey) String() string { return key.kind + ":" + key.id }

type stage3Record struct {
	key    stage3RecordKey
	at     string
	object map[string]any
}

func (s *stage3Typed) configIssues() stage3Issues {
	var docs []stage3JSON
	var issues stage3Issues
	dir := filepath.Join(s.root, "config")
	err := filepath.WalkDir(dir, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !slices.Contains([]string{".json", ".jsonc"}, filepath.Ext(full)) {
			return nil
		}
		name, err := filepath.Rel(s.root, full)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		if filepath.Ext(full) == ".jsonc" {
			body = config.StripJSONC(body)
		}
		doc, err := stage3DecodeJSON(body)
		if err != nil {
			issues.add(name, "%v", err)
		} else {
			docs = append(docs, stage3JSON{filepath.ToSlash(name), doc})
		}
		return nil
	})
	if err != nil {
		issues.add("config", "canonical config input unavailable: %v", err)
	}
	if len(docs) == 0 {
		issues.add("config", "missing valid definition records")
	}
	atoms := make(map[string]bool)
	for _, atom := range core.DefaultRegistry().List() {
		atoms[atom.ID] = true
	}
	// The live registry verifies that all app IDs actually resolve to bound
	// atoms. Read the composition root's declared IDs for static validation.
	if root := s.packages[s.module]; root != nil && root.pkg != nil {
		if ids, ok := root.pkg.Scope().Lookup("appAtomIDs").(*types.Const); ok && ids.Val().Kind() == constant.String {
			for _, id := range strings.Fields(constant.StringVal(ids.Val())) {
				atoms[id] = true
			}
		}
	}
	return append(issues, stage3CheckJSON(docs, atoms)...)
}

func stage3DecodeJSON(body []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	value, err := stage3JSONValue(decoder, "$")
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected JSON after first document")
	}
	return value, nil
}

func stage3JSONValue(d *json.Decoder, at string) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", at, err)
	}
	switch token {
	case json.Delim('{'):
		fields := map[string]any{}
		for d.More() {
			field, err := d.Token()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", at, err)
			}
			key := field.(string)
			if _, exists := fields[key]; exists {
				return nil, fmt.Errorf("%s.%s: duplicate key", at, key)
			}
			value, err := stage3JSONValue(d, at+"."+key)
			if err != nil {
				return nil, err
			}
			fields[key] = value
		}
		_, err = d.Token()
		return fields, err
	case json.Delim('['):
		var items []any
		for d.More() {
			value, err := stage3JSONValue(d, fmt.Sprintf("%s[%d]", at, len(items)))
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		_, err = d.Token()
		return items, err
	default:
		return token, nil
	}
}

func stage3JSONWalk(value any, at string, visit func(map[string]any, string)) {
	switch v := value.(type) {
	case []any:
		for i, child := range v {
			stage3JSONWalk(child, fmt.Sprintf("%s[%d]", at, i), visit)
		}
	case map[string]any:
		visit(v, at)
		for _, key := range stage3JSONKeys(v) {
			stage3JSONWalk(v[key], at+"."+key, visit)
		}
	}
}

func stage3JSONKeys(obj map[string]any) []string {
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func stage3String(value any) string {
	text, _ := value.(string)
	return text
}

func stage3Normalized(value string) string {
	return strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, strings.ToLower(value))
}

func propertyExclusion(value string) bool {
	name := stage3Normalized(value)
	switch name {
	case "hidden", "formhidden", "readonly", "immutable", "internalonly", "editableonly":
		return true
	}
	for _, prefix := range []string{"omitfrom", "hidein", "skipin", "excludeproperty", "excludefield"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func stage3Property(value string) bool {
	switch stage3Normalized(value) {
	case "id", "kind", "createdat", "updatedat", "starstatus", "pinstatus", "markstatus", "archivestatus", "snoozeduntil",
		"column", "systemcolumn", "system", "systemproperty", "status", "properties", "property",
		"custom", "extra", "extrafield", "relation", "relations", "readonly", "immutable":
		return true
	}
	return false
}

var stage3FactToken = regexp.MustCompile(`(?i)(?:[a-z_$][a-z0-9_.$-]*|\[\s*["'][^"']+["']\s*\]|!=|==|[!()])`)

func stage3FactGuard(value string, aliases map[string]string) bool {
	tokens := stage3FactToken.FindAllString(value, -1)
	for i, token := range tokens {
		if strings.EqualFold(token, "facts") && i+1 < len(tokens) && strings.HasPrefix(tokens[i+1], "[") {
			token += "." + strings.Trim(tokens[i+1], "[] \"'\t")
		}
		if !strings.HasPrefix(strings.ToLower(token), "facts.") && aliases[stage3Normalized(token)] == "" {
			continue
		}
		fact := stage3ResolveAlias(strings.TrimPrefix(strings.ToLower(token), "facts."), aliases)
		if !stage3Property(fact) && !propertyExclusion(fact) {
			continue
		}
		before := i - 1
		for before >= 0 && tokens[before] == "(" {
			before--
		}
		if before >= 0 && (tokens[before] == "!" || strings.EqualFold(tokens[before], "not")) {
			return true
		}
		after := i + 1
		for after < len(tokens) && (strings.HasPrefix(tokens[after], "[") || tokens[after] == ")") {
			after++
		}
		if after+1 < len(tokens) && stage3FalseComparison(tokens[after], tokens[after+1]) ||
			i >= 2 && stage3FalseComparison(tokens[i-1], tokens[i-2]) {
			return true
		}
	}
	return false
}

func stage3FalseComparison(op, value string) bool {
	return op == "==" && strings.EqualFold(value, "false") || op == "!=" && strings.EqualFold(value, "true")
}

func stage3AliasKey(value string) string {
	return stage3Normalized(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "facts."))
}

func stage3ResolveAlias(value string, aliases map[string]string) string {
	seen := map[string]bool{}
	for {
		value = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "facts.")
		key := stage3AliasKey(value)
		if seen[key] || aliases[key] == "" {
			return value
		}
		seen[key] = true
		value = aliases[key]
	}
}

func stage3Aliases(docs []stage3JSON) map[string]string {
	aliases := map[string]string{}
	for _, doc := range docs {
		stage3JSONWalk(doc.value, doc.name, func(obj map[string]any, _ string) {
			if values, ok := obj["aliases"].(map[string]any); ok {
				for _, key := range stage3JSONKeys(values) {
					if name := stage3String(values[key]); name != "" {
						aliases[stage3AliasKey(key)] = name
					}
				}
			}
			kind, id := stage3String(obj["kind"]), stage3String(obj["id"])
			if kind == "alias" && id != "" {
				if target := stage3String(obj["target"]); target != "" {
					aliases[stage3AliasKey(id)] = target
				}
			}
			if id == "" {
				id = stage3String(obj["name"])
			}
			if id != "" {
				if alternate, ok := obj["aliases"].([]any); ok {
					for _, alias := range alternate {
						if name := stage3String(alias); name != "" {
							aliases[stage3AliasKey(name)] = id
						}
					}
				}
			}
		})
	}
	return aliases
}

func stage3Overlay(obj map[string]any) bool {
	overlay, _ := obj["overlay"].(bool)
	return overlay || slices.Contains([]string{"overlay", "modal"}, stage3String(obj["kind"])) ||
		slices.Contains([]string{"overlay", "modal"}, stage3String(obj["placement"]))
}

func stage3CheckJSON(docs []stage3JSON, atoms map[string]bool) stage3Issues {
	var issues stage3Issues
	aliases := stage3Aliases(docs)
	records := map[stage3RecordKey]stage3Record{}
	var ordered []stage3Record
	modalModes := map[string]bool{}
	for _, doc := range docs {
		items, ok := doc.value.([]any)
		if !ok {
			issues.add(doc.name, "shipped config must be an array of definition records")
			continue
		}
		for i, item := range items {
			at := fmt.Sprintf("%s[%d]", doc.name, i)
			obj, _ := item.(map[string]any)
			key := stage3RecordKey{stage3String(obj["kind"]), stage3String(obj["id"])}
			if key.kind == "" || key.id == "" {
				issues.add(at, "definition requires kind and id")
				continue
			}
			if prev, exists := records[key]; exists {
				issues.add(at, "duplicate definition %s (first at %s)", key, prev.at)
			} else {
				record := stage3Record{key, at, obj}
				records[key] = record
				ordered = append(ordered, record)
			}
		}
		stage3JSONWalk(items, doc.name, func(obj map[string]any, at string) {
			kind := stage3String(obj["kind"])
			if kind == "modal" || kind == "KindModal" {
				issues.add(at+".kind", "modal nodes must use the reusable overlay kind")
			}
			if stage3Overlay(obj) {
				mode := stage3Ref(obj["mode"], "mode")
				modalModes[mode.id] = true
				if stage3Ref(obj["base"], "mode").id == "normal" {
					issues.add(at+".base", "overlay must not inherit normal")
				}
			}
			stage3CheckJSONProperties(&issues, obj, at, aliases)
		})
	}
	graph := map[stage3RecordKey][]stage3RecordKey{}
	for _, record := range ordered {
		if record.key.kind == "mode" && (stage3Overlay(record.object) || modalModes[record.key.id]) &&
			stage3Ref(record.object["base"], "mode").id == "normal" {
			issues.add(record.at+".base", "modal mode cannot inherit normal")
		}
		if record.key.kind == "page" && stage3Overlay(record.object) {
			mode := stage3Ref(record.object["mode"], "mode")
			if target, ok := records[mode]; !ok || !stage3Overlay(target.object) {
				issues.add(record.at+".mode", "overlay page must reference a declared overlay mode")
			}
		}
		graph[record.key] = stage3References(&issues, record, records, atoms)
		if record.key.kind == "binding" {
			stage3CheckBracketKeys(&issues, record)
		}
	}
	// Follow inherited modes as well as direct edges: a modal cannot
	// inherit normal through a generic intermediate base or alias.
	for _, record := range ordered {
		if record.key.kind != "mode" || !stage3Overlay(record.object) && !modalModes[record.key.id] {
			continue
		}
		seen := map[stage3RecordKey]bool{}
		for base := stage3Ref(record.object["base"], "mode"); base.id != "" && !seen[base]; {
			seen[base] = true
			next := stage3Ref(records[base].object["base"], "mode")
			if next.id == "normal" {
				issues.add(record.at+".base", "modal mode inherits normal through %s", base.id)
				break
			}
			base = next
		}
	}
	stage3CheckReferenceCycles(&issues, ordered, graph)
	return issues
}

func stage3CheckJSONProperties(issues *stage3Issues, obj map[string]any, at string, aliases map[string]string) {
	for _, key := range stage3JSONKeys(obj) {
		value := obj[key]
		prop := stage3ResolveAlias(key, aliases)
		loc := at + "." + key
		name := stage3Normalized(key)
		if propertyExclusion(prop) {
			issues.add(loc, "property visibility/editability exclusion %s", key)
		}
		switch name {
		case "when", "guard", "condition", "enabledwhen", "visiblewhen", "editablewhen":
			if stage3FactGuard(stage3String(value), aliases) {
				issues.add(loc, "negative guard excludes a property category")
			}
		case "exclude", "omit", "skip", "without", "excludeproperties", "excludefields", "omitproperties", "skipfields", "excludedproperties", "excludedfields", "propertyexclusions":
			if stage3ExcludesProperty(value, aliases) {
				issues.add(loc, "property data exclusion")
			}
		}
	}
	if stage3String(obj["kind"]) == "property" {
		id := stage3ResolveAlias(stage3String(obj["id"]), aliases)
		if propertyExclusion(id) {
			issues.add(at+".id", "property %s encodes hidden or read-only behavior", id)
		}
	}
}

func stage3ExcludesProperty(value any, aliases map[string]string) bool {
	switch v := value.(type) {
	case string:
		return stage3Property(stage3ResolveAlias(v, aliases))
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return stage3ExcludesProperty(item, aliases) })
	case map[string]any:
		for key, item := range v {
			if stage3Property(stage3ResolveAlias(key, aliases)) || stage3ExcludesProperty(item, aliases) {
				return true
			}
		}
	}
	return false
}

func stage3Ref(value any, expected string) stage3RecordKey {
	switch v := value.(type) {
	case string:
		if kind, id, ok := strings.Cut(v, ":"); ok {
			return stage3RecordKey{kind, id}
		}
		return stage3RecordKey{expected, v}
	case map[string]any:
		return stage3RecordKey{stage3String(v["kind"]), stage3String(v["id"])}
	}
	return stage3RecordKey{}
}

func stage3References(issues *stage3Issues, record stage3Record, records map[stage3RecordKey]stage3Record, atoms map[string]bool) []stage3RecordKey {
	var linked []stage3RecordKey
	add := func(value any, at, expected string) {
		key := stage3Ref(value, expected)
		if key.kind == "command" {
			key.kind = "verb"
			if _, exists := records[key]; !exists {
				key.kind = "atom"
			}
		}
		validKind := expected == "" || key.kind == expected ||
			expected == "command" && (key.kind == "verb" || key.kind == "atom")
		_, exists := records[key]
		if key.id == "" || !validKind || !exists && !(key.kind == "atom" && atoms[key.id]) {
			issues.add(at, "unresolved or invalid reference %s", key)
			return
		}
		linked = append(linked, key)
	}
	obj := record.object
	native := map[string]map[string]string{
		"binding": {"mode": "mode", "command": "command"},
		"mode":    {"base": "mode"},
		"page":    {"mode": "mode"},
		"cli":     {"action": "command"},
	}
	for _, name := range stage3JSONKeys(obj) {
		if kind := native[record.key.kind][name]; kind != "" {
			add(obj[name], record.at+"."+name, kind)
		}
	}
	if record.key.kind == "binding" {
		if layer, ok := obj["layer"].(map[string]any); ok {
			if modes, ok := layer["modes"].([]any); ok {
				for i, mode := range modes {
					add(mode, fmt.Sprintf("%s.layer.modes[%d]", record.at, i), "mode")
				}
			}
		}
	}
	if record.key.kind == "verb" {
		if atom, exists := obj["atom"]; exists {
			add(atom, record.at+".atom", "atom")
		}
		if steps, ok := obj["steps"].([]any); ok {
			for i, item := range steps {
				step, _ := item.(map[string]any)
				add(step["command"], fmt.Sprintf("%s.steps[%d].command", record.at, i), "command")
			}
		} else if _, exists := obj["steps"]; exists {
			issues.add(record.at+".steps", "verb composition requires a step array")
		}
	}
	if raw, exists := obj["refs"]; exists {
		if refs, ok := raw.([]any); ok {
			for i, ref := range refs {
				add(ref, fmt.Sprintf("%s.refs[%d]", record.at, i), "")
			}
		} else {
			issues.add(record.at+".refs", "expected array of qualified references")
		}
	}
	return linked
}

func stage3CheckBracketKeys(issues *stage3Issues, record stage3Record) {
	keys, ok := record.object["keys"].([]any)
	if !ok {
		return
	}
	for _, key := range keys {
		stroke := stage3String(key)
		want := map[string]string{"[": "page.prev", "]": "page.next"}[stroke]
		if want == "" {
			continue
		}
		command := stage3Ref(record.object["command"], "command")
		if len(keys) != 1 || command.id != want {
			issues.add(record.at+".keys", "explicit %s stroke belongs exclusively to %s", stroke, want)
		}
	}
}

func stage3CheckReferenceCycles(issues *stage3Issues, ordered []stage3Record, graph map[stage3RecordKey][]stage3RecordKey) {
	state := map[stage3RecordKey]uint8{}
	var stack []stage3RecordKey
	var dfs func(stage3RecordKey)
	dfs = func(key stage3RecordKey) {
		state[key] = 1
		stack = append(stack, key)
		for _, next := range graph[key] {
			switch state[next] {
			case 1:
				index := slices.Index(stack, next)
				var names []string
				for _, node := range stack[index:] {
					names = append(names, node.String())
				}
				issues.add(key.String(), "cyclic definition reference %s", strings.Join(append(names, next.String()), " -> "))
			case 0:
				dfs(next)
			}
		}
		stack = stack[:len(stack)-1]
		state[key] = 2
	}
	for _, record := range ordered {
		if state[record.key] == 0 {
			dfs(record.key)
		}
	}
}
