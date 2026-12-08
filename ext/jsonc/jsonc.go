// Package jsonc connects the formats engine to Ochazuke's JSONC normalizer.
package jsonc

import (
	"bytes"

	"ofam.dev/ochazuke/config"
)

// Normalize preserves the document codec's historical cleaned-text coordinates.
func Normalize(src []byte) []byte {
	clean := config.StripJSONC(src)
	if !bytes.HasSuffix(src, []byte("\n")) || !bytes.HasSuffix(clean, []byte("\n")) {
		return clean
	}
	// The previous normalizer discarded the final byte inside an unclosed
	// block comment. Appending a closing delimiter only disappears when
	// the upstream scanner was still inside that comment at EOF.
	probe := append(append([]byte(nil), src...), '*', '/')
	if bytes.Equal(clean, config.StripJSONC(probe)) {
		return clean[:len(clean)-1]
	}
	return clean
}
