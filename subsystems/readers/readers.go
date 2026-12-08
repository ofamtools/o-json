// Package readers projects ordered records through declarative profiles.
package readers

// Readers is the stateless profile projection entry.
type Readers struct{}

func New() Readers { return Readers{} }

func (Readers) Project(input ReaderInput) (Timeline, error) {
	return NewTimeline(input).Project()
}

func Project(input ReaderInput) (Timeline, error) { return NewTimeline(input).Project() }
