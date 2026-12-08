package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"ofam.dev/ochazuke/ui"
)

func childCount(v any) int {
	switch t := v.(type) {
	case Object:
		return len(t)
	case []any:
		return len(t)
	}
	return 0
}

func eachChild(v any, fn func(part PathPart, name string, child any)) {
	switch t := v.(type) {
	case Object:
		for _, f := range t {
			fn(pathKey(f.Key), f.Key, f.Value)
		}
	case []any:
		for i, e := range t {
			fn(pathIdx(i), "["+strconv.Itoa(i)+"]", e)
		}
	}
}

// valueText is a compact one-line rendering of any value.
func valueText(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case json.Number:
		return t.String()
	case bool:
		return strconv.FormatBool(t)
	}
	b, err := FormatJSON(v, false)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func valueTone(v any) string {
	switch v.(type) {
	case string:
		return "success"
	case json.Number:
		return "warning"
	case bool, nil:
		return "info"
	}
	return "text"
}

func nodeSummary(v any) string {
	switch t := v.(type) {
	case Object:
		return fmt.Sprintf(" {%d}", len(t))
	case []any:
		return fmt.Sprintf(" [%d]", len(t))
	case string:
		return ": " + strconv.Quote(clipText(t, 80))
	}
	return ": " + valueText(v)
}

func clipText(s string, w int) string {
	if r := []rune(s); w > 1 && len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s
}

func singleLine(s string) string {
	return strings.NewReplacer("\r\n", "⏎", "\n", "⏎", "\r", "⏎", "\t", " ").Replace(s)
}

func textLine(t, tone string) ui.ViewNode {
	return ui.ViewNode{Kind: ui.KindText, Tone: tone, Props: map[string]any{"text": t}}
}
