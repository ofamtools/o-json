package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// NestedScanner is the ScanOptions.Nested func built from NestedDocuments:
// it lists the JSON and Markdown held in the strings of a top-level document,
// recursing into JSON found inside Markdown (EmbeddedOptions.Scan is wired to
// ScanDocuments). Nested JSON carries its parsed value, nested Markdown its
// text. Start and End are byte offsets in the containing string's text, with
// Line and Col locating Start; blocks found inside Markdown have their real
// offsets in that text. Lane E (the TUI list) reuses it.
func NestedScanner(eo EmbeddedOptions) func(parent Document, opts ScanOptions) []Document {
	return func(parent Document, _ ScanOptions) []Document {
		// The embedded scan runs once per Markdown string; keep its spans so
		// the blocks NestedDocuments reports can be given theirs, in order.
		found := map[string][]Document{}
		eo.Scan = func(text string) []any {
			docs, _ := ScanDocuments(text, ScanOptions{Extract: ExtractAlways})
			var vals []any
			for _, d := range docs {
				if d.Parent < 0 {
					found[text] = append(found[text], d)
					vals = append(vals, d.Value)
				}
			}
			return vals
		}
		nested := NestedDocuments(parent.Value, eo)
		next := map[int]int{} // blocks of each Markdown parent already placed
		out := make([]Document, 0, len(nested))
		for _, n := range nested {
			d := Document{Parent: n.Parent, Origin: OriginNested, Kind: n.Kind, Value: n.Value}
			if n.Kind == EmbeddedMarkdown {
				d.Value = n.Text
			}
			if len(n.Path) > 0 {
				d.Path = n.Path.String()
			}
			d.Start, d.End, d.Line, d.Col = 0, len(n.Text), 1, 1
			if n.Path == nil && n.Parent >= 0 {
				// a block found inside the Markdown string of its parent
				pt := nested[n.Parent].Text
				if blocks := found[pt]; next[n.Parent] < len(blocks) {
					b := blocks[next[n.Parent]]
					d.Start, d.End, d.Line, d.Col, d.Fence = b.Start, b.End, b.Line, b.Col, b.Fence
					next[n.Parent]++
				}
			}
			out = append(out, d)
		}
		return out
	}
}

// docRecord is one document in the documents subcommand's json and jsonl
// output: the Document fields plus its value.
type docRecord struct {
	Index  int             `json:"index"`
	Parent int             `json:"parent"`
	Kind   string          `json:"kind"`
	Origin string          `json:"origin"`
	Line   int             `json:"line"`
	Col    int             `json:"col"`
	Start  int             `json:"start"`
	End    int             `json:"end"`
	Path   string          `json:"path,omitempty"`
	Fence  string          `json:"fence,omitempty"`
	Label  string          `json:"label"`
	Value  json.RawMessage `json:"value"`
}

// documentsCmd implements `o-json documents FILE|-|--clipboard [--from FMT]
// [--nested=false] [--format text|json|jsonl] [--values]`.
func documentsCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usage := "usage: " + subUsage["documents"]
	fs := flag.NewFlagSet("o-json documents", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	from := fs.String("from", "", "input format: json, jsonl, jsonc, yaml, toml, csv, tsv, embedded (default: auto)")
	format := fs.String("format", "text", "output format: text, json or jsonl")
	values := fs.Bool("values", false, "print only each document's value, one compact JSON per line (for jq)")
	nested := fs.Bool("nested", true, "list the JSON and Markdown held in string values")
	extract := fs.String("extract", ExtractAuto, "find documents in text that is not JSON: auto, always or off")
	pos, err := parseArgs(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "o-json documents: expected 1 argument, got %d\n%s\n", len(pos), usage)
		return 2
	}
	fail := func(code int, err error) int {
		fmt.Fprintf(stderr, "o-json documents: %v\n", err)
		return code
	}
	switch *format {
	case "text", "json", "jsonl":
	default:
		return fail(2, fmt.Errorf("--format %q: use text, json or jsonl", *format))
	}
	raw, err := readSource(pos[0], stdin)
	if err != nil {
		return fail(1, err)
	}
	inFmt := *from
	if inFmt == "" && pos[0] != "-" {
		inFmt = InferInputFormat(pos[0])
	}
	opts := ScanOptions{Extract: *extract}
	if *nested {
		opts.Nested = NestedScanner(DefaultEmbeddedOptions())
	}
	p, err := ParseInput(raw, inFmt, opts)
	if err != nil {
		return fail(1, fmt.Errorf("%s: %w", pos[0], err))
	}
	var out bytes.Buffer
	if err := writeDocuments(&out, p.Docs, *format, *values); err != nil {
		return fail(1, err)
	}
	if _, err := stdout.Write(out.Bytes()); err != nil {
		return fail(1, err)
	}
	return 0
}

func compactJSON(v any) (json.RawMessage, error) {
	data, err := FormatJSON(v, false)
	return json.RawMessage(data), err
}

func writeDocuments(w io.Writer, docs []Document, format string, values bool) error {
	if values {
		for _, d := range docs {
			data, err := compactJSON(d.Value)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "%s\n", data)
		}
		return nil
	}
	if format == "text" {
		depth := make([]int, len(docs))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "index\tparent\tkind\torigin\tline\tcol\tstart\tend\tpath\tlabel")
		for i, d := range docs {
			if d.Parent >= 0 && d.Parent < i {
				depth[i] = depth[d.Parent] + 1
			}
			path := d.Path
			if path == "" {
				path = "-"
			}
			fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s%s\n", d.Index, d.Parent, d.Kind, d.Origin,
				d.Line, d.Col, d.Start, d.End, path, strings.Repeat("  ", depth[i]), tableCell(d.Label))
		}
		return tw.Flush()
	}
	recs := make([]docRecord, len(docs))
	for i, d := range docs {
		val, err := compactJSON(d.Value)
		if err != nil {
			return err
		}
		recs[i] = docRecord{d.Index, d.Parent, d.Kind, d.Origin, d.Line, d.Col, d.Start, d.End, d.Path, d.Fence, d.Label, val}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if format == "json" {
		enc.SetIndent("", "  ")
		return enc.Encode(recs)
	}
	for _, r := range recs {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return nil
}
