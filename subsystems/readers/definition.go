package readers

// Definition is a pure declarative JSON specification for projecting
// heterogeneous structured records into a unified timeline/reader view.
type Definition struct {
	Name          string              `json:"name"`
	Description   string              `json:"description,omitempty"`
	DefaultFormat string              `json:"defaultFormat,omitempty"`
	Adapters      []ReaderAdapter     `json:"adapters"`
	Toggles       []ReaderToggle      `json:"toggles,omitempty"`
	Timeline      ReaderTimelineStyle `json:"timeline,omitempty"`
}

// ReaderAdapter declares how one provider/record shape matches and emits entries.
type ReaderAdapter struct {
	Name    string              `json:"name"`
	Match   []ReaderMatchRule   `json:"match"`
	Emit    []ReaderEmitRule    `json:"emit,omitempty"`
	Extract map[string][]string `json:"extract,omitempty"`
}

// ReaderMatchRule tests a single path condition on a JSON value.
type ReaderMatchRule struct {
	Path    string   `json:"path"`
	Exists  *bool    `json:"exists,omitempty"`
	IsArray *bool    `json:"isArray,omitempty"`
	Equals  string   `json:"equals,omitempty"`
	In      []string `json:"in,omitempty"`
	Prefix  string   `json:"prefix,omitempty"`
}

// ReaderEmitRule extracts one canonical entry (or one per element of ForEach).
type ReaderEmitRule struct {
	ForEach    string              `json:"forEach,omitempty"`
	Match      []ReaderMatchRule   `json:"match,omitempty"`
	RequireAny []string            `json:"requireAny,omitempty"`
	Extract    map[string][]string `json:"extract"`
}

// ReaderToggle declares a boolean or regex/substring filter toggle in pure data.
type ReaderToggle struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Kind       string   `json:"kind"` // "bool" or "pattern"
	Default    any      `json:"default,omitempty"`
	MatchKind  []string `json:"matchKind,omitempty"`
	MatchField string   `json:"matchField,omitempty"`
	Key        string   `json:"key,omitempty"`
}

// ReaderStyleHint describes semantic presentation tokens for a role or entry kind.
type ReaderStyleHint struct {
	Icon  string `json:"icon,omitempty"`
	Label string `json:"label,omitempty"`
	Tone  string `json:"tone,omitempty"`
}

// ReaderTimelineStyle maps roles and kinds to presentation hints.
type ReaderTimelineStyle struct {
	Roles map[string]ReaderStyleHint `json:"roles,omitempty"`
	Kinds map[string]ReaderStyleHint `json:"kinds,omitempty"`
}

// ReaderState holds live toggle values for an active Reader.
type ReaderState struct {
	Bools    map[string]bool
	Patterns map[string]string
}

// DefaultReaderState initializes a ReaderState from a reader's declarative defaults.
func DefaultReaderState(r Definition) ReaderState {
	st := ReaderState{Bools: map[string]bool{}, Patterns: map[string]string{}}
	for _, t := range r.Toggles {
		switch t.Kind {
		case "bool":
			v := true
			if b, ok := t.Default.(bool); ok {
				v = b
			}
			st.Bools[t.ID] = v
		case "pattern":
			s, _ := t.Default.(string)
			st.Patterns[t.ID] = s
		}
	}
	return st
}
