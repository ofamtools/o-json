package documents

import (
	"crypto/sha256"

	"ofam.dev/o-json/subsystems/values"
)

// Persisted keeps the working representation and exact successful disk bytes.
type Persisted struct {
	expectedRaw string
	path        string
	raw         string
	revision    values.Revision
	fingerprint [sha256.Size]byte
}

func NewPersisted(path, raw, disk string, revision values.Revision) Persisted {
	return capturedSave(path, raw, disk, raw, revision)
}

func capturedSave(path, raw, disk, expectedRaw string, revision values.Revision) Persisted {
	return Persisted{path: path, raw: raw, revision: revision, expectedRaw: expectedRaw, fingerprint: sha256.Sum256([]byte(disk))}
}

func (p Persisted) MatchesWorking(raw string, revision values.Revision) bool {
	return p.expectedRaw == raw && p.revision.Equal(revision)
}

func (p Persisted) Path() string                 { return p.path }
func (p Persisted) Raw() string                  { return p.raw }
func (p Persisted) Revision() values.Revision    { return p.revision }
func (p Persisted) MatchesDisk(data string) bool { return p.fingerprint == sha256.Sum256([]byte(data)) }

// Savepoint remembers the last successful persistence of an open buffer.
type Savepoint struct{ saved Persisted }

func NewSavepoint(initial Persisted) *Savepoint { return &Savepoint{saved: initial} }

func (s *Savepoint) Acknowledge(result Persisted) { s.saved = result }
func (s *Savepoint) Dirty(raw string) bool        { return raw != s.saved.Raw() }
func (s *Savepoint) MatchesDisk(data string) bool { return s.saved.MatchesDisk(data) }
