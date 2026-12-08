package main

import "ofam.dev/o-json/subsystems/documents"

const (
	EmbeddedNone     = documents.EmbeddedNone
	EmbeddedJSON     = documents.EmbeddedJSON
	EmbeddedMarkdown = documents.EmbeddedMarkdown
)

type EmbeddedOptions = documents.EmbeddedOptions

func DefaultEmbeddedOptions() EmbeddedOptions { return documents.DefaultEmbeddedOptions() }

func DetectEmbedded(text string, options EmbeddedOptions) (string, any) {
	kind, value := documents.DetectEmbedded(text, nativeEmbeddedOptions(options))
	return kind, fromFormatValue(value)
}

func looksLikeMarkdown(text string) bool { return documents.LooksLikeMarkdown(text) }

type NestedDoc struct {
	Index  int
	Parent int
	Depth  int
	Path   Path
	Kind   string
	Text   string
	Value  any
}

func NestedDocuments(value any, options EmbeddedOptions) []NestedDoc {
	nested := documents.NestedDocuments(operationValue(value), nativeEmbeddedOptions(options))
	out := make([]NestedDoc, len(nested))
	for i, doc := range nested {
		var path Path
		if !doc.Path().IsRoot() {
			path, _ = ParsePath(doc.Path().String())
		}
		out[i] = NestedDoc{Index: doc.Index(), Parent: doc.Parent(), Depth: doc.Depth(), Path: path, Kind: doc.Kind(), Text: doc.Text(), Value: fromFormatValue(doc.NativeValue())}
	}
	return out
}

func nativeEmbeddedOptions(options EmbeddedOptions) documents.EmbeddedOptions {
	if scan := options.Scan; scan != nil {
		options.Scan = func(text string) []any {
			raw := scan(text)
			out := make([]any, len(raw))
			for i, item := range raw {
				out[i] = operationValue(item)
			}
			return out
		}
	}
	return options
}

func legacyNestedScanner(options EmbeddedOptions) func(Document, ScanOptions) []Document {
	scan := documents.NestedScanner(nativeEmbeddedOptions(options))
	return func(parent Document, _ ScanOptions) []Document {
		parent.Value = operationValue(parent.Value)
		results := scan(parent, documents.ScanOptions{})
		for i := range results {
			results[i].Value = fromFormatValue(results[i].Value)
		}
		return results
	}
}
