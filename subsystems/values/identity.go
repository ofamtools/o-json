package values

import "fmt"

// Ref identifies one document, region, or other noun.
type Ref struct {
	Kind string
	ID   string
}

type Revision struct {
	ref        Ref
	generation uint64
}

func NewRevision(ref Ref, generation uint64) Revision {
	return Revision{ref: ref, generation: generation}
}

func (r Revision) Ref() Ref                  { return r.ref }
func (r Revision) Generation() uint64        { return r.generation }
func (r Revision) Equal(other Revision) bool { return r == other }
func (r Revision) Next() Revision            { return NewRevision(r.ref, r.generation+1) }

// Location is a typed path in one document revision. Its enclosing result
// indicates presence, so a location at the root is a genuine coordinate.
type Location struct {
	ref      Ref
	revision Revision
	path     Path
}

func NewLocation(ref Ref, revision Revision, path Path) Location {
	return Location{ref: ref, revision: revision, path: path}
}

func (l Location) Ref() Ref           { return l.ref }
func (l Location) Revision() Revision { return l.revision }
func (l Location) Path() Path         { return l.path }

func (l Location) Equal(other Location) bool {
	return l.ref == other.Ref() && l.revision.Equal(other.Revision()) && l.path.Equal(other.Path())
}

// Span is a half-open byte interval in an original source.
type Span struct {
	source Ref
	start  int
	end    int
}

func NewSpan(source Ref, start, end int) (Span, error) {
	if start < 0 || end < start {
		return Span{}, fmt.Errorf("invalid source span [%d, %d)", start, end)
	}
	return Span{source: source, start: start, end: end}, nil
}

func (s Span) Source() Ref          { return s.source }
func (s Span) Start() int           { return s.start }
func (s Span) End() int             { return s.end }
func (s Span) Contains(at int) bool { return s.start <= at && at < s.end }
