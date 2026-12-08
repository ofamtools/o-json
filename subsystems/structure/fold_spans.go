package structure

import "ofam.dev/o-json/subsystems/values"

// FoldSpan is a balanced multi-line JSON block in the raw source. Byte
// intervals are half-open and lines are zero-based, as in the raw editor.
type FoldSpan struct {
	span      values.Span
	openLine  int
	closeLine int
	depth     int
	opener    byte
}

func (f FoldSpan) Span() values.Span { return f.span }
func (f FoldSpan) OpenLine() int     { return f.openLine }
func (f FoldSpan) CloseLine() int    { return f.closeLine }
func (f FoldSpan) Depth() int        { return f.depth }
func (f FoldSpan) Opener() byte      { return f.opener }

type FoldSpans struct {
	items []FoldSpan
}

func (f FoldSpans) ItemCount() int { return len(f.items) }
func (f FoldSpans) Empty() bool    { return len(f.items) == 0 }

func (f FoldSpans) At(index int) (FoldSpan, bool) {
	if index < 0 || index >= len(f.items) {
		return FoldSpan{}, false
	}
	return f.items[index], true
}

// Enclosing returns the innermost fold that covers the given line.
func (f FoldSpans) Enclosing(line int) (FoldSpan, bool) {
	var best FoldSpan
	found := false
	for _, fold := range f.items {
		if fold.covers(line) && (!found || fold.innerThan(best)) {
			best, found = fold, true
		}
	}
	return best, found
}

func (f FoldSpan) covers(line int) bool { return f.openLine <= line && line <= f.closeLine }

func (f FoldSpan) innerThan(other FoldSpan) bool {
	if f.depth != other.Depth() {
		return f.depth > other.Depth()
	}
	return f.closeLine-f.openLine < other.CloseLine()-other.OpenLine()
}

type foldOpening struct {
	offset int
	line   int
	opener byte
}

func (o foldOpening) close(source values.Ref, offset, line, depth int, closer byte) (FoldSpan, bool) {
	if !o.matches(closer) || line == o.line {
		return FoldSpan{}, false
	}
	span, err := values.NewSpan(source, o.offset, offset+1)
	if err != nil {
		return FoldSpan{}, false
	}
	return FoldSpan{span: span, openLine: o.line, closeLine: line, depth: depth, opener: o.opener}, true
}

func (o foldOpening) matches(closer byte) bool {
	return (o.opener == '{' && closer == '}') || (o.opener == '[' && closer == ']')
}

type foldScanner struct {
	source  values.Ref
	stack   []foldOpening
	folds   []FoldSpan
	line    int
	quoted  bool
	escaped bool
}

func scanSpans(raw string, source values.Ref) FoldSpans {
	scanner := foldScanner{source: source}
	for offset := 0; offset < len(raw); offset++ {
		scanner.read(raw[offset], offset)
	}
	return scanner.spans()
}

func (s *foldScanner) spans() FoldSpans {
	return FoldSpans{items: s.folds}
}

func (s *foldScanner) read(ch byte, offset int) {
	switch {
	case ch == '\n':
		s.line++
		s.escaped = false
	case s.quoted:
		s.readString(ch)
	case ch == '"':
		s.quoted = true
	case ch == '{' || ch == '[':
		s.stack = append(s.stack, foldOpening{offset: offset, line: s.line, opener: ch})
	case ch == '}' || ch == ']':
		s.close(ch, offset)
	}
}

func (s *foldScanner) readString(ch byte) {
	switch {
	case s.escaped:
		s.escaped = false
	case ch == '\\':
		s.escaped = true
	case ch == '"':
		s.quoted = false
	}
}

func (s *foldScanner) close(ch byte, offset int) {
	top := len(s.stack) - 1
	if top < 0 || !s.stack[top].matches(ch) {
		return
	}
	open := s.stack[top]
	s.stack = s.stack[:top]
	if fold, ok := open.close(s.source, offset, s.line, top, ch); ok {
		s.folds = append(s.folds, fold)
	}
}
