package main

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"ofam.dev/o-json/subsystems/workspace"
)

// The CLI transport also serves clipboard reads before a document session exists.
var hostWorkspace = newHostWorkspace()

func newHostWorkspace() *workspace.Workspace {
	peer := workspace.New(workspace.Dependencies{})
	if err := workspace.Register("default", peer); err != nil {
		panic(err)
	}
	return peer
}

func runTerminal(ctx context.Context, model tea.Model) error {
	return hostWorkspace.Start(ctx, workspace.Launch{Model: model})
}

func systemOpener() func(string) error {
	ctx := context.Background()
	result, _ := hostWorkspace.Dispatch(ctx, workspace.Input{CheckBrowser: true})
	if !result.TransportAvailable() {
		return nil
	}
	return func(target string) error {
		return hostWorkspace.Start(ctx, workspace.Launch{URL: target})
	}
}

func clipboardAvailable(peer *workspace.Workspace, action workspace.ClipboardAction) bool {
	result, _ := peer.Dispatch(context.Background(), workspace.Input{
		Clipboard: workspace.Clipboard{Action: action},
	})
	return result.TransportAvailable()
}
