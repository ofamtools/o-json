package main

import (
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

// installVerbs delegates aliases and composed commands to the same atom
// handlers used for direct key, palette and runtime invocations.
func (a *appCatalog) installVerbs(engine *core.Engine, contextFor func(core.State) []core.ContextFrame) {
	for _, row := range a.Definitions().ByKind("verb") {
		atom, _ := row.Property("atom")
		id := row.Key().ID
		if atom == id {
			// The application or framework already registers this atom.
			continue
		}
		engine.Handle(id, a.verbHandler(engine, contextFor))
	}
}

func (a *appCatalog) verbHandler(engine *core.Engine, contextFor func(core.State) []core.ContextFrame) core.Handler {
	return func(state core.State, command core.Command) core.StepResult {
		steps, err := a.Definitions().Commands(command)
		if err != nil {
			return core.Next(state, core.EmitEffect{Command: command})
		}
		result := core.Next(state)
		for _, step := range steps {
			next := engine.Step(result.State, contextFor(result.State), core.CommandEvent{Command: step})
			result.State = next.State
			result.Effects = append(result.Effects, next.Effects...)
			result.Trace.Commands = append(result.Trace.Commands, next.Trace.Commands...)
		}
		return result
	}
}

func (a *appCatalog) VerbAliases(id string) []string {
	row, _ := a.Definitions().ByKey(values.Ref{Kind: "verb", ID: id})
	var data struct {
		Meta struct {
			Aliases []string `json:"aliases"`
		} `json:"meta"`
	}
	_ = row.Decode(&data)
	return data.Meta.Aliases
}
