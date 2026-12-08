package documents

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ofam.dev/o-json/subsystems/values"
)

// WorkingState carries working text and its last successfully decoded input.
type WorkingState struct {
	raw        string
	set        DocumentSet
	diagnostic error
	steps      any
}

func (s WorkingState) Raw() string            { return s.raw }
func (s WorkingState) Documents() DocumentSet { return s.set }
func (s WorkingState) Error() error           { return s.diagnostic }
func (s WorkingState) Steps() any             { return s.steps }
func (s WorkingState) Empty() bool {
	return strings.TrimSpace(s.raw) == "" && len(s.set.records()) == 0
}

func (s WorkingState) Status() string {
	if s.diagnostic == nil {
		return ""
	}
	diagnostic := s.Diagnostic()
	if diagnostic.Line() > 0 {
		return fmt.Sprintf("incomplete JSON: line %d, col %d", diagnostic.Line(), diagnostic.Column())
	}
	return "incomplete JSON: " + diagnostic.Message()
}

func (s WorkingState) Diagnostic() values.Diagnostic {
	if s.diagnostic == nil {
		return values.Diagnostic{}
	}
	data := values.DiagnosticData{Message: s.diagnostic.Error(), Offset: diagnosticOffset(s.diagnostic, s.raw)}
	var located interface {
		Offset() int
		Line() int
		Column() int
	}
	if errors.As(s.diagnostic, &located) {
		data.Offset, data.Line, data.Column = located.Offset(), located.Line(), located.Column()
	} else if data.Offset >= 0 {
		head := s.raw[:data.Offset]
		data.Line = strings.Count(head, "\n") + 1
		data.Column = utf8.RuneCountInString(head[strings.LastIndexByte(head, '\n')+1:]) + 1
	}
	return values.NewDiagnostic(data)
}

func diagnosticOffset(err error, raw string) int {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		off := int(syntax.Offset) - 1
		return min(max(off, 0), len(raw))
	}
	return -1
}

func (s WorkingState) withSteps(steps any) WorkingState {
	s.steps = steps
	return s
}

func (s WorkingState) parse(source SourceText, scan ScanOptions) WorkingState {
	s.raw = source.Raw
	if strings.TrimSpace(s.raw) == "" {
		s.set, s.diagnostic = DocumentSet{}, nil
		return s
	}
	set, err := NewExtraction(source, scan).Scan()
	s.diagnostic = err
	if err == nil {
		s.set = set
	}
	return s
}
