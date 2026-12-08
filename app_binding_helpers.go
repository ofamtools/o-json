package main

import (
	"ofam.dev/ochazuke/core"
	"strings"
)

func keyBind(mode, keys, cmd, when string, args map[string]any) core.Binding {
	return core.Binding{Mode: mode, Keys: strings.Fields(keys), Command: cmd, When: when, Args: args}
}

func classBind(mode, cls, cmd string) core.Binding {
	return core.Binding{Mode: mode, Class: cls, Command: cmd, Args: map[string]any{"key": "$key", "text": "$text"}}
}
