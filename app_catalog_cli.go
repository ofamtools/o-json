package main

import (
	"encoding/json"
	"fmt"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/oden"
)

type cliDefinition struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Usage    string   `json:"usage"`
	Help     string   `json:"help"`
	Audience string   `json:"audience"`
	Action   string   `json:"action"`
	Aliases  []string `json:"aliases"`
}

func (a *appCatalog) cliCommands(atoms map[string]oden.Command) []oden.Command {
	definitions := a.Definitions()
	var commands []oden.Command
	for _, descriptor := range decodeDefinitions[cliDefinition](definitions, "cli") {
		steps, err := definitions.Commands(core.Command{ID: descriptor.Action})
		if err != nil {
			continue
		}
		command := cliCommand(steps, atoms)
		command.Name, command.Summary, command.Usage = descriptor.ID, descriptor.Title, descriptor.Usage
		command.Aliases = append(command.Aliases, descriptor.Aliases...)
		if descriptor.Audience == "machine" {
			command.Audience = oden.AudienceMachine
		}
		commands = append(commands, command)
	}
	return commands
}

func cliCommand(steps []core.Command, atoms map[string]oden.Command) oden.Command {
	if len(steps) == 1 {
		if atom, ok := atoms[steps[0].ID]; ok {
			return atom
		}
	}
	return oden.Command{Handle: func(c *oden.Ctx) error {
		for _, step := range steps {
			if err := invokeCLIAtom(c, step, atoms[step.ID]); err != nil {
				return err
			}
		}
		return nil
	}}
}

func invokeCLIAtom(c *oden.Ctx, step core.Command, atom oden.Command) error {
	if atom.Handle != nil {
		return atom.Handle(c)
	}
	if atom.Run != nil {
		return atom.Run(c.Context, c.Args)
	}
	return fmt.Errorf("command %q has no CLI handler", step.ID)
}

func (a *appCatalog) CLIHelp(id string) string {
	for _, descriptor := range decodeDefinitions[cliDefinition](a.Definitions(), "cli") {
		if descriptor.ID == id {
			return descriptor.Help
		}
	}
	return ""
}

// Export reads the same effective settings and bindings that build the TUI.
func (a *appCatalog) Export(jsonl bool) ([]byte, error) {
	if jsonl {
		lines, err := config.ExportSettingsJSONL(a.Settings().Merged())
		if err != nil {
			return nil, err
		}
		keys, err := config.ExportBindingsJSONL(a.Bindings())
		return append(lines, keys...), err
	}
	return json.MarshalIndent(a.Definitions().All(), "", "  ")
}
