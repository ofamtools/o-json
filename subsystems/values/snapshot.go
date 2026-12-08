package values

import "slices"

// RegionData carries inspectable pane assignment and selection facts.
type RegionData struct {
	Pane, Source Ref
	Revision     Revision
	Cursor       Location
	HasCursor    bool
	Reveal       RowIdentity
	HasReveal    bool
}

type RegionSnapshot struct{ data RegionData }

func (r RegionSnapshot) Pane() Ref                   { return r.data.Pane }
func (r RegionSnapshot) Source() Ref                 { return r.data.Source }
func (r RegionSnapshot) Revision() Revision          { return r.data.Revision }
func (r RegionSnapshot) Cursor() (Location, bool)    { return r.data.Cursor, r.data.HasCursor }
func (r RegionSnapshot) Reveal() (RowIdentity, bool) { return r.data.Reveal, r.data.HasReveal }

type Regions struct{ entries []RegionData }

func (r Regions) ItemCount() int { return len(r.entries) }
func (r Regions) Empty() bool    { return len(r.entries) == 0 }
func (r Regions) At(i int) (RegionSnapshot, bool) {
	if i < 0 || i >= len(r.entries) {
		return RegionSnapshot{}, false
	}
	return RegionSnapshot{data: r.entries[i]}, true
}

type SnapshotData struct {
	Active   Ref
	Regions  []RegionData
	Version  uint64
	Scope    PairScope
	Pair     PairSelection
	Register Register
}

// Snapshot is the immutable publication of one completed interaction.
type Snapshot struct {
	regions   []RegionData
	active    Ref
	version   uint64
	scope     PairScope
	pair      PairSelection
	register  Register
	transport TransportResult
}

func NewSnapshot(input SnapshotData) Snapshot {
	return Snapshot{
		regions: slices.Clone(input.Regions), active: input.Active, version: input.Version,
		scope: input.Scope, pair: input.Pair, register: input.Register,
	}
}

func (s Snapshot) Regions() Regions    { return Regions{entries: s.regions} }
func (s Snapshot) Active() Ref         { return s.active }
func (s Snapshot) Version() uint64     { return s.version }
func (s Snapshot) Scope() PairScope    { return s.scope }
func (s Snapshot) Pair() PairSelection { return s.pair }
func (s Snapshot) Register() Register  { return s.register }

func (s Snapshot) Region(pane Ref) (RegionSnapshot, bool) {
	for _, region := range s.regions {
		if region.Pane == pane {
			return RegionSnapshot{data: region}, true
		}
	}
	return RegionSnapshot{}, false
}

func (s Snapshot) Cursor(pane Ref) (Location, bool) {
	region, _ := s.Region(pane)
	return region.Cursor()
}

func (s Snapshot) Reveal(pane Ref) (RowIdentity, bool) {
	region, _ := s.Region(pane)
	return region.Reveal()
}

func (s Snapshot) WithTransport(result TransportResult) Snapshot {
	s.transport = result
	return s
}

func (s Snapshot) ClipboardText() string    { return s.transport.Text() }
func (s Snapshot) TransportAvailable() bool { return s.transport.Available() }
