package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ofam.dev/o-json/subsystems/readers"
)

// Reader is the declarative profile loaded by the host catalog.
type Reader = readers.Definition
type ReaderAdapter = readers.ReaderAdapter
type ReaderMatchRule = readers.ReaderMatchRule
type ReaderEmitRule = readers.ReaderEmitRule
type ReaderToggle = readers.ReaderToggle
type ReaderStyleHint = readers.ReaderStyleHint
type ReaderTimelineStyle = readers.ReaderTimelineStyle

// TimelineEntry is one canonical projected timeline item.
type TimelineEntry struct {
	SourceIndex int    `json:"sourceIndex"`
	Adapter     string `json:"adapter,omitempty"`
	Role        string `json:"role,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Timestamp   string `json:"timestamp,omitempty"`
	Model       string `json:"model,omitempty"`
	Text        string `json:"text,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
	ToolCallID  string `json:"toolCallId,omitempty"`
	ToolName    string `json:"toolName,omitempty"`
	ToolInput   any    `json:"toolInput,omitempty"`
	ToolOutput  string `json:"toolOutput,omitempty"`
}

type ReaderState = readers.ReaderState

func DefaultReaderState(r Reader) ReaderState { return readers.DefaultReaderState(r) }

// LoadReaders loads embedded built-in readers and overlays user-defined
// JSON readers from ~/.config/o-json/readers/*.json and <cfgDir>/readers/*.json.
func LoadReaders(cfgDir string) ([]Reader, error) {
	return readerCatalogDefinitions(cfgDir)
}

func userReaderDirs(cfgDir string) []string {
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".config", "o-json", "readers"))
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		dirs = append(dirs, filepath.Join(xdg, "o-json", "readers"))
	}
	if cfgDir != "" {
		dirs = append(dirs, filepath.Join(cfgDir, "readers"))
	}
	var uniq []string
	seen := map[string]bool{}
	for _, d := range dirs {
		clean := filepath.Clean(d)
		if !seen[clean] {
			seen[clean] = true
			uniq = append(uniq, clean)
		}
	}
	return uniq
}

// FindReader looks up a named reader from embedded + user directories.
func FindReader(name, cfgDir string) (Reader, bool, error) {
	list, err := LoadReaders(cfgDir)
	if err != nil {
		return Reader{}, false, err
	}
	for _, r := range list {
		if strings.EqualFold(r.Name, name) {
			return r, true, nil
		}
	}
	return Reader{}, false, nil
}

// ProjectTimeline runs the active profile against the backing ordered value.
func ProjectTimeline(v any, reader Reader, state ReaderState) []TimelineEntry {
	timeline, _ := readers.Project(readers.ReaderInput{Root: operationValue(v), Definition: reader, State: state, EncodeJSON: encodeOperationJSON})
	return legacyTimeline(timeline)
}

func legacyTimeline(timeline readers.Timeline) []TimelineEntry {
	entries := timeline.Entries()
	if entries == nil {
		return nil
	}
	out := make([]TimelineEntry, len(entries))
	for i, entry := range entries {
		data := entry.Data()
		out[i] = TimelineEntry{
			SourceIndex: data.SourceIndex, Adapter: data.Adapter, Role: data.Role, Kind: data.Kind,
			Timestamp: data.Timestamp, Model: data.Model, Text: data.Text, Thinking: data.Thinking,
			ToolCallID: data.ToolCallID, ToolName: data.ToolName,
			ToolInput: operationLegacyValue(data.ToolInput), ToolOutput: data.ToolOutput,
		}
	}
	return out
}

// TimelineFromValue converts an already-canonical or raw JSON value into TimelineEntries
// (using ai-session reader as fallback when records are raw logs).
func TimelineFromValue(v any) []TimelineEntry {
	if timeline, ok := readers.Canonical(operationValue(v), encodeOperationJSON); ok {
		return legacyTimeline(timeline)
	}
	if r, ok, _ := FindReader("ai-session", ""); ok {
		return ProjectTimeline(v, r, DefaultReaderState(r))
	}
	return nil
}

func emptyReaderValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	case Object:
		return len(t) == 0
	}
	return false
}

// TimelineEntriesValue converts timeline entries back into []any of ordered Objects
// for JSON/JSONL encoding.
func TimelineEntriesValue(entries []TimelineEntry) []any {
	out := make([]any, 0, len(entries))
	for _, e := range entries {
		o := Object{
			{"sourceIndex", json.Number(strconv.Itoa(e.SourceIndex))},
			{"role", e.Role},
			{"kind", e.Kind},
		}
		if e.Timestamp != "" {
			o = append(o, Field{"timestamp", e.Timestamp})
		}
		if e.Adapter != "" {
			o = append(o, Field{"adapter", e.Adapter})
		}
		if e.Model != "" {
			o = append(o, Field{"model", e.Model})
		}
		if e.Text != "" {
			o = append(o, Field{"text", e.Text})
		}
		if e.Thinking != "" {
			o = append(o, Field{"thinking", e.Thinking})
		}
		if e.ToolName != "" {
			o = append(o, Field{"toolName", e.ToolName})
		}
		if !emptyReaderValue(e.ToolInput) {
			o = append(o, Field{"toolInput", e.ToolInput})
		}
		if e.ToolOutput != "" {
			o = append(o, Field{"toolOutput", e.ToolOutput})
		}
		out = append(out, o)
	}
	return out
}

func roleStyleHint(role string, style *ReaderTimelineStyle) ReaderStyleHint {
	if style != nil {
		if h, ok := style.Roles[role]; ok {
			return h
		}
	}
	label := strings.ToUpper(role)
	if label == "" {
		label = "EVENT"
	}
	return ReaderStyleHint{Icon: "•", Label: label, Tone: "text"}
}

func kindStyleHint(kind string, style *ReaderTimelineStyle) ReaderStyleHint {
	if style != nil {
		if h, ok := style.Kinds[kind]; ok {
			return h
		}
	}
	return ReaderStyleHint{Icon: "•", Label: kind, Tone: "text"}
}

// ExportMarkdownTimeline writes entries as a readable Markdown timeline document.
func ExportMarkdownTimeline(w io.Writer, entries []TimelineEntry, style *ReaderTimelineStyle) error {
	for i, e := range entries {
		if i > 0 {
			fmt.Fprintln(w)
		}
		rh := roleStyleHint(e.Role, style)
		kh := kindStyleHint(e.Kind, style)
		header := fmt.Sprintf("### %s %s", rh.Icon, rh.Label)
		if e.Kind != "" && e.Kind != "message" {
			header += " · " + kh.Label
		}
		if e.ToolName != "" {
			header += " `" + e.ToolName + "`"
		}
		if e.Timestamp != "" {
			header += " (" + e.Timestamp + ")"
		}
		fmt.Fprintln(w, header)
		fmt.Fprintln(w)
		switch e.Kind {
		case "thinking":
			fmt.Fprintln(w, "<details>")
			fmt.Fprintln(w, "<summary>Thinking</summary>")
			fmt.Fprintln(w)
			fmt.Fprintln(w, e.Thinking)
			fmt.Fprintln(w)
			fmt.Fprintln(w, "</details>")
		case "tool_call":
			if !emptyReaderValue(e.ToolInput) {
				fmt.Fprintln(w, "```json")
				if s, ok := e.ToolInput.(string); ok {
					fmt.Fprintln(w, s)
				} else if b, err := FormatJSON(e.ToolInput, true); err == nil {
					fmt.Fprintln(w, string(b))
				}
				fmt.Fprintln(w, "```")
			}
			if e.ToolOutput != "" {
				fmt.Fprintln(w, "\n**Output:**")
				fmt.Fprintln(w, "```")
				fmt.Fprintln(w, e.ToolOutput)
				fmt.Fprintln(w, "```")
			}
		case "tool_result":
			fmt.Fprintln(w, "```")
			fmt.Fprintln(w, e.ToolOutput)
			fmt.Fprintln(w, "```")
		default:
			if e.Text != "" {
				fmt.Fprintln(w, e.Text)
			}
		}
	}
	return nil
}

// ExportTextTimeline writes a compact plain-text timeline for terminal piping.
func ExportTextTimeline(w io.Writer, entries []TimelineEntry, style *ReaderTimelineStyle) error {
	for _, e := range entries {
		rh := roleStyleHint(e.Role, style)
		kh := kindStyleHint(e.Kind, style)
		head := fmt.Sprintf("[%d] %s %s", e.SourceIndex, rh.Icon, rh.Label)
		if e.Kind != "" && e.Kind != "message" {
			head += " [" + kh.Label + "]"
		}
		if e.ToolName != "" {
			head += " " + e.ToolName
		}
		if e.Timestamp != "" {
			head += " " + e.Timestamp
		}
		body := timelineSummaryText(e)
		fmt.Fprintf(w, "%s: %s\n", head, singleLine(body))
	}
	return nil
}

func timelineSummaryText(e TimelineEntry) string {
	switch e.Kind {
	case "thinking":
		return e.Thinking
	case "tool_call":
		if !emptyReaderValue(e.ToolInput) {
			return valueText(e.ToolInput)
		}
		return e.ToolOutput
	case "tool_result":
		return e.ToolOutput
	default:
		if e.Text != "" {
			return e.Text
		}
		if e.Thinking != "" {
			return e.Thinking
		}
		return e.ToolOutput
	}
}

// readerCmd implements `o-json reader list [--format text|json] [--config DIR]`.
func readerCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usage := "usage: " + subUsage["reader"]
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if args[0] != "list" {
		fmt.Fprintf(stderr, "o-json reader: unknown subcommand %q (use list)\n%s\n", args[0], usage)
		return 2
	}
	fs := flag.NewFlagSet("o-json reader list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	cfg := fs.String("config", configDir(), "directory holding readers/*.json")
	if _, err := parseArgs(fs, args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	list, err := LoadReaders(*cfg)
	if err != nil {
		fmt.Fprintf(stderr, "o-json reader list: %v\n", err)
		return 1
	}
	switch *format {
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(list); err != nil {
			fmt.Fprintf(stderr, "o-json reader list: %v\n", err)
			return 1
		}
	case "text":
		for _, r := range list {
			fmt.Fprintf(stdout, "%-16s  %-6s  %s\n", r.Name, r.DefaultFormat, r.Description)
		}
	default:
		fmt.Fprintf(stderr, "o-json reader list: --format %q: use text or json\n", *format)
		return 2
	}
	return 0
}

// timelineCmd implements `o-json timeline FILE|- [--reader ai-session] [--from FMT] [--hide-thinking] [--hide-tools] [--tools PATTERN] [--export text|md|jsonl|json] [--config DIR]`.
func timelineCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usage := "usage: " + subUsage["timeline"]
	fs := flag.NewFlagSet("o-json timeline", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	readerName := fs.String("reader", "ai-session", "declarative reader name")
	from := fs.String("from", "", "input format (default: reader's defaultFormat or auto)")
	hideThinking := fs.Bool("hide-thinking", false, "hide thinking entries")
	hideTools := fs.Bool("hide-tools", false, "hide tool call/result entries")
	toolsPat := fs.String("tools", "", "regex/substring filter for toolName")
	exportFmt := fs.String("export", "text", "export format: text, md, jsonl or json")
	cfg := fs.String("config", configDir(), "directory holding readers/*.json")
	pos, err := parseArgs(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "o-json timeline: expected 1 argument, got %d\n%s\n", len(pos), usage)
		return 2
	}
	fail := func(code int, err error) int {
		fmt.Fprintf(stderr, "o-json timeline: %v\n", err)
		return code
	}
	reader, ok, err := FindReader(*readerName, *cfg)
	if err != nil {
		return fail(1, err)
	}
	if !ok {
		return fail(2, fmt.Errorf("unknown reader %q (run `o-json reader list`)", *readerName))
	}
	raw, err := readSource(pos[0], stdin)
	if err != nil {
		return fail(1, err)
	}
	inFmt := *from
	if inFmt == "" && pos[0] != "-" {
		inFmt = InferInputFormat(pos[0])
	}
	if inFmt == "" {
		inFmt = reader.DefaultFormat
	}
	v, _, err := ParseFormat(raw, inFmt)
	if err != nil {
		return fail(1, fmt.Errorf("%s: %w", pos[0], err))
	}
	st := DefaultReaderState(reader)
	if *hideThinking {
		st.Bools["thinking"] = false
	}
	if *hideTools {
		st.Bools["tools"] = false
	}
	if *toolsPat != "" {
		st.Patterns["toolPattern"] = *toolsPat
	}
	entries := ProjectTimeline(v, reader, st)
	var buf bytes.Buffer
	switch NormalizeFormat(*exportFmt) {
	case "text":
		err = ExportTextTimeline(&buf, entries, &reader.Timeline)
	case "md":
		err = ExportMarkdownTimeline(&buf, entries, &reader.Timeline)
	case "jsonl":
		var data []byte
		data, err = encode(TimelineEntriesValue(entries), "jsonl")
		buf.Write(data)
	case "json":
		var data []byte
		data, err = encode(TimelineEntriesValue(entries), "pretty")
		buf.Write(data)
	default:
		return fail(2, fmt.Errorf("--export %q: use text, md, jsonl or json", *exportFmt))
	}
	if err != nil {
		return fail(1, err)
	}
	if _, err := stdout.Write(buf.Bytes()); err != nil {
		return fail(1, err)
	}
	return 0
}
