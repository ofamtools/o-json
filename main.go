// Command o-json is a terminal JSON workspace built on Ochazuke v2: a
// structure tree beside table, nested, pretty and raw views, relational
// flatten, shape flips, live jq, buffers and splits. The structure, flatten
// and query subcommands print the same answers without a TTY.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ofam.dev/ochazuke/cli"
	"ofam.dev/oden"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// run dispatches through the uniform Oden v2 / Ochazuke v2 CLI shell while
// preserving positional FILE opening, stdin piping, and the structure,
// flatten, and query subcommands.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	app := newOdenApp(args, stdin, stdout, stderr)
	return oden.Report(stderr, progName(), app.Run(context.Background()))
}

func progName() string {
	if parent := os.Getenv("ODEN_PARENT"); parent != "" {
		return parent + " json"
	}
	return "o-json"
}

func newOdenApp(args []string, stdin io.Reader, stdout, stderr io.Writer) *oden.App {
	catalog := loadAppCatalog(configDir())
	info := cli.AppInfo{
		Name:    "o-json",
		Version: Version,
		Summary: "Terminal JSON workspace: structure tree, table/nested/pretty/raw views, relational flatten, live jq",
		Modes:   catalog.Modes, Bindings: catalog.Bindings, Specs: catalog.Specs, ExportConfig: catalog.Export,
		RunTUI: func(ctx context.Context, tuiArgs []string) error {
			if code := interactive(ctx, tuiArgs, stdin, stdout, stderr); code != 0 {
				return &oden.ExitError{Code: code}
			}
			return nil
		},
		RunSmoke: func(out io.Writer, _ bool) error {
			return runSmoke(out, "")
		},
	}

	app := cli.NewApp(info, args, oden.WithStdio(stdin, stdout, stderr))

	subCmd := func(name string) oden.Command {
		return oden.Command{
			Run: func(_ context.Context, subArgs []string) error {
				if code := subcommand(name, subArgs, stdin, stdout, stderr); code != 0 {
					return &oden.ExitError{Code: code}
				}
				return nil
			},
		}
	}

	atoms := map[string]oden.Command{}
	for _, name := range []string{"structure", "flatten", "query", "convert", "run", "reader", "documents", "timeline"} {
		atoms["cli."+name] = subCmd(name)
	}
	atoms["cli.tutorial"] = tutorialCommand(stdout, stderr)
	atoms["cli.capabilities"] = oden.Command{
		Handle: func(c *oden.Ctx) error {
			p, err := c.Parse(nil)
			if err != nil {
				return err
			}
			entries := app.Catalog().Entries
			cmds := make([]string, 0, len(entries))
			for _, e := range entries {
				cmds = append(cmds, e.Name)
			}
			out := oden.Capabilities{
				Name:         "o-json",
				Version:      Version,
				Summary:      info.Summary,
				Capabilities: []string{"tui", "jq", "flatten", "structure", "convert", "recipes", "readers", "timeline", "documents", "clipboard"},
				Commands:     cmds,
			}
			if p.Format() == "json" {
				return c.WriteJSON(out)
			}
			rows := [][]string{
				{"name", out.Name},
				{"version", out.Version},
				{"summary", out.Summary},
				{"capabilities", strings.Join(out.Capabilities, ", ")},
				{"commands", strings.Join(out.Commands, ", ")},
			}
			return c.WriteTable([]string{"field", "value"}, rows)
		},
	}
	app.Add(catalog.cliCommands(atoms)...)

	// Preserve positional FILE opening (`o-json data.json`), `--edit`, `--config`,
	// and stdin piping (`cat data.json | o-json` or `o-json -`).
	app.Default = func(ctx context.Context, rootArgs []string) error {
		if code := interactive(ctx, rootArgs, stdin, stdout, stderr); code != 0 {
			return &oden.ExitError{Code: code}
		}
		return nil
	}

	app.HelpText = appUsage(catalog)
	return app
}

const usage = `usage: o-json [--edit] [--format FMT] [--reader NAME] [--config DIR] [FILE|-|--clipboard]
       o-json --smoke [FILE]
       %s
       %s
       %s
       %s
       %s
       %s
       %s
       %s

With no FILE, o-json opens an editable scratch buffer, or reads stdin when
it is piped (JSON or JSONL). A FILE opens read-only; --edit or ctrl+e makes
it editable. A FILE that does not exist yet opens empty and editable. Press
? for the live key help, : for commands.

flags:
`

func appUsage(catalog *appCatalog) string {
	return fmt.Sprintf(usage, catalog.CLIHelp("structure"), catalog.CLIHelp("flatten"),
		catalog.CLIHelp("query"), catalog.CLIHelp("convert"), catalog.CLIHelp("run"),
		catalog.CLIHelp("reader"), catalog.CLIHelp("timeline"), catalog.CLIHelp("documents"))
}

func interactive(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("o-json", flag.ContinueOnError)
	fl.SetOutput(stderr)
	edit := fl.Bool("edit", false, "open FILE or stdin editable")
	smoke := fl.Bool("smoke", false, "run the scripted session without a TTY, print the frame and checks")
	format := fl.String("format", "", "explicit input format: json, jsonl, jsonc, yaml, toml, csv, tsv (default: auto json/jsonl)")
	readerName := fl.String("reader", "", "declarative reader to activate on open (e.g. ai-session)")
	clip := fl.Bool("clipboard", false, "open the clipboard text as the input")
	cfg := fl.String("config", configDir(), "directory holding bindings.json, themes.json, settings.json and readers/")
	fl.Usage = func() {
		fmt.Fprint(stderr, appUsage(loadAppCatalog(*cfg)))
		fl.PrintDefaults()
	}
	pos, err := parseArgs(fl, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) > 1 {
		fmt.Fprintf(stderr, "o-json: one FILE at a time (got %d); open more with ctrl+o\n", len(pos))
		return 2
	}
	file := ""
	if len(pos) == 1 {
		file = pos[0]
	}
	if *clip && file != "" {
		fmt.Fprintln(stderr, "o-json: --clipboard and FILE are exclusive")
		return 2
	}
	if *smoke {
		if err := runSmoke(stdout, file); err != nil {
			fmt.Fprintln(stderr, "o-json smoke:", err)
			return 1
		}
		return 0
	}
	inFmt := NormalizeFormat(*format)
	if inFmt == "" && *readerName != "" {
		if r, ok, _ := FindReader(*readerName, *cfg); ok && r.DefaultFormat != "" {
			inFmt = r.DefaultFormat
		}
	}
	var b *Buffer
	auto := file == "" && !*clip && piped(stdin)
	if *clip {
		text, err := readClipboard()
		if err != nil {
			fmt.Fprintln(stderr, "o-json:", err)
			return 1
		}
		b, _ = NewBufferWithFormat("", text, inFmt, *edit)
		b.Name = "[clipboard]"
	} else if auto || file == "-" {
		raw, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, "o-json: stdin:", err)
			return 1
		}
		if auto && len(raw) == 0 {
			file = ""
		} else {
			b, _ = NewBufferWithFormat("", string(raw), inFmt, *edit)
			b.Name = "[stdin]"
		}
	}
	switch {
	case b != nil:
	case file == "":
		b = NewScratch()
	default:
		if b, err = OpenBufferWithFormat(file, inFmt, *edit); err != nil {
			fmt.Fprintln(stderr, "o-json:", err)
			return 1
		}
	}
	// With piped stdin, Bubble Tea reads keys from the controlling TTY.
	if err := runTerminal(ctx, newShellWithReader(b, *cfg, *readerName)); err != nil {
		fmt.Fprintln(stderr, "o-json:", err)
		return 1
	}
	return 0
}

// piped reports whether stdin is a pipe or file rather than a terminal.
func piped(stdin io.Reader) bool {
	f, ok := stdin.(interface{ Stat() (os.FileInfo, error) })
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice == 0
}

// configDir is $XDG_CONFIG_HOME/o-json-next, else ~/.config/o-json-next.
func configDir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "o-json-next")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "o-json-next")
	}
	return ""
}
