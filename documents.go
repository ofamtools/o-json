package main

import "ofam.dev/o-json/subsystems/documents"

const (
	DocObject   = documents.DocObject
	DocArray    = documents.DocArray
	DocMarkdown = documents.DocMarkdown
	DocJSON     = documents.DocJSON

	OriginWhole    = documents.OriginWhole
	OriginRecord   = documents.OriginRecord
	OriginEmbedded = documents.OriginEmbedded
	OriginNested   = documents.OriginNested

	ExtractAuto   = documents.ExtractAuto
	ExtractAlways = documents.ExtractAlways
	ExtractOff    = documents.ExtractOff
)

var ErrNoDocuments = documents.ErrNoDocuments
var DefaultDocLabels = append([]string(nil), documents.DefaultDocLabels...)

type Document = documents.RecordInput

type ScanOptions struct {
	Extract   string
	KeepEmpty bool
	Labels    []string
	Nested    func(Document, ScanOptions) []Document
}

type Parsed struct {
	Value     any
	JSONL     bool
	Extracted bool
	Docs      []Document
}

func ParseInput(raw, format string, options ScanOptions) (Parsed, error) {
	extraction := documents.NewExtraction(documents.SourceText{Raw: raw, Format: format}, formatScanOptions(options))
	set, err := extraction.Scan()
	return legacyDocumentSet(set), legacyFormatError(err)
}

func ScanDocuments(raw string, options ScanOptions) ([]Document, error) {
	result, err := ParseInput(raw, "", options)
	return result.Docs, err
}

func formatScanOptions(options ScanOptions) documents.ScanOptions {
	result := documents.ScanOptions{Extract: options.Extract, KeepEmpty: options.KeepEmpty, Labels: options.Labels}
	if options.Nested != nil {
		result.Nested = func(parent documents.RecordInput, _ documents.ScanOptions) []documents.RecordInput {
			parent.Value = fromFormatValue(parent.Value)
			out := options.Nested(parent, options)
			for i := range out {
				out[i].Value = operationValue(out[i].Value)
			}
			return out
		}
	}
	return result
}

func legacyDocumentSet(set documents.DocumentSet) Parsed {
	var records []Document
	for _, record := range set.Records() {
		data := record.Data()
		data.Value = fromFormatValue(data.Value)
		records = append(records, data)
	}
	return Parsed{Value: fromFormatValue(set.NativeValue()), JSONL: set.JSONL(), Extracted: set.Extracted(), Docs: records}
}

func plural(count int, noun string) string { return documents.Plural(count, noun) }
func clipLabel(text string) string         { return documents.ClipLabel(text) }
