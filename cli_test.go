package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestConfigDirEndsInNext(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if got := configDir(); got != filepath.Join("/x", "o-json-next") {
		t.Fatalf("xdg: %q", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	if got := configDir(); got != "" && filepath.Base(got) != "o-json-next" {
		t.Fatalf("default: %q", got)
	}
}

func TestSplitPathsKeepsQuotedCommas(t *testing.T) {
	got, err := splitPaths(`["x,y"], orders[].id,a["b]"]`)
	want := []string{`["x,y"]`, `orders[].id`, `a["b]"]`}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := splitPaths(`["x,y`); err == nil {
		t.Fatal("unclosed quote accepted")
	}
}

func TestDashLeadingWordsArePositional(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	compact := fs.Bool("compact", false, "")
	pos, err := parseArgs(fs, []string{"-", "-.a", "--compact", "-1"})
	if err != nil || !*compact || !reflect.DeepEqual(pos, []string{"-", "-.a", "-1"}) {
		t.Fatalf("pos=%q compact=%v err=%v", pos, *compact, err)
	}
	fs = flag.NewFlagSet("t", flag.ContinueOnError)
	fs.Bool("compact", false, "")
	pos, _ = parseArgs(fs, []string{"f", "--", "-compact"})
	if !reflect.DeepEqual(pos, []string{"f", "-compact"}) {
		t.Fatalf("after --: %q", pos)
	}
}

func TestFlattenSelectTable(t *testing.T) {
	in := `[{"x,y":1,"note":"a\tb","orders":[{"id":7}]}]`
	var out, errb bytes.Buffer
	code := subcommand("flatten", []string{"-", "--select", `["x,y"],note,orders[].id`, "--format", "table"}, strings.NewReader(in), &out, &errb)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	got := out.String()
	if !strings.Contains(got, `a\tb`) || strings.Contains(got, "\t") || !strings.Contains(got, "---") {
		t.Fatalf("table:\n%s", got)
	}
}

func TestDocumentsCmd(t *testing.T) {
	var out, errb bytes.Buffer
	if code := subcommand("documents", []string{"testdata/embedded-page.md", "--format", "jsonl"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	var recs []docRecord
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var r docRecord
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		recs = append(recs, r)
	}
	if len(recs) < 2 || recs[0].Kind != DocObject || recs[0].Origin != OriginEmbedded || recs[0].End <= recs[0].Start {
		t.Fatalf("top document wrong: %+v", recs)
	}
	md := recs[1]
	if md.Kind != DocMarkdown || md.Parent != 0 || md.Path != "props.markdown" || md.End != len("# H\n\n- a\n") {
		t.Errorf("nested markdown wrong: %+v", md)
	}
	out.Reset()
	if code := subcommand("documents", []string{"testdata/embedded-page.md"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Fatalf("text: code %d: %s", code, errb.String())
	}
	if text := out.String(); !strings.HasPrefix(text, "index") || !strings.Contains(text, "props.markdown") {
		t.Errorf("text listing:\n%s", text)
	}
	out.Reset()
	subcommand("documents", []string{"testdata/embedded-page.md", "--values"}, strings.NewReader(""), &out, &errb)
	if lines := strings.Split(strings.TrimSpace(out.String()), "\n"); len(lines) != len(recs) || !json.Valid([]byte(lines[1])) {
		t.Errorf("--values:\n%s", out.String())
	}
}

func TestClipboardSubcommands(t *testing.T) {
	old := pasterFor
	defer func() { pasterFor = old }()
	pasterFor = func() func() (string, error) {
		return func() (string, error) { return "see {\"a\": [1, 2]} here", nil }
	}
	var out, errb bytes.Buffer
	if code := subcommand("documents", []string{"--clipboard", "--format", "jsonl"}, strings.NewReader("ignored"), &out, &errb); code != 0 || !strings.Contains(out.String(), `"kind":"object"`) {
		t.Fatalf("documents: code %d out %q err %q", code, out.String(), errb.String())
	}
	out.Reset()
	if code := subcommand("structure", []string{"--clipboard", "--from", "embedded"}, strings.NewReader(""), &out, &errb); code != 0 || !strings.Contains(out.String(), "a") {
		t.Fatalf("structure: code %d out %q err %q", code, out.String(), errb.String())
	}
	pasterFor = func() func() (string, error) { return nil }
	errb.Reset()
	if code := subcommand("structure", []string{"--clipboard"}, strings.NewReader(""), &out, &errb); code != 1 || !strings.Contains(errb.String(), "no clipboard tool") {
		t.Errorf("no tool: code %d err %q", code, errb.String())
	}
}
