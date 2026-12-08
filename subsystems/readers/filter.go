package readers

import (
	"regexp"
	"slices"
	"strings"
)

func filterTimeline(entries []EntryData, definition Definition, state ReaderState) []Entry {
	filters := compileFilters(definition.Toggles, state)
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if allowsEntry(filters, entry) {
			out = append(out, newEntry(entry))
		}
	}
	return out
}

func compileFilters(toggles []ReaderToggle, state ReaderState) []entryFilter {
	var filters []entryFilter
	for _, toggle := range toggles {
		switch toggle.Kind {
		case "bool":
			if !toggleEnabled(toggle, state) {
				filters = append(filters, entryFilter{kinds: toggle.MatchKind, exclude: true})
			}
		case "pattern":
			pattern := strings.TrimSpace(state.Patterns[toggle.ID])
			if pattern != "" {
				re, _ := regexp.Compile("(?i)" + pattern)
				filters = append(filters, entryFilter{kinds: toggle.MatchKind, field: toggle.MatchField, regex: re, text: strings.ToLower(pattern)})
			}
		}
	}
	return filters
}

func toggleEnabled(toggle ReaderToggle, state ReaderState) bool {
	if enabled, ok := state.Bools[toggle.ID]; ok {
		return enabled
	}
	enabled, set := toggle.Default.(bool)
	return !set || enabled
}

type entryFilter struct {
	kinds   []string
	exclude bool
	field   string
	regex   *regexp.Regexp
	text    string
}

func (f entryFilter) allows(entry EntryData) bool {
	if len(f.kinds) > 0 && !slices.Contains(f.kinds, entry.Kind) {
		return true
	}
	if f.exclude {
		return false
	}
	target := entryFieldValue(entry, f.field)
	if f.regex != nil {
		return f.regex.MatchString(target)
	}
	return strings.Contains(strings.ToLower(target), f.text)
}

func allowsEntry(filters []entryFilter, entry EntryData) bool {
	for _, filter := range filters {
		if !filter.allows(entry) {
			return false
		}
	}
	return true
}
