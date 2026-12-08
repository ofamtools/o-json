package values

// QuerySlot identifies independent query ownership within a host session.
type QuerySlot struct {
	Session Ref
	Pane    Ref
	Buffer  Ref
	Purpose string
}

// QueryInput captures the exact input and identity of a query run.
type QueryInput struct {
	Slot       QuerySlot
	Revision   Revision
	Generation uint64
	Raw        string
	Expression string
}

// RunToken binds a result to its captured source and query generation.
type RunToken struct {
	slot       QuerySlot
	revision   Revision
	generation uint64
}

func NewRunToken(input QueryInput) RunToken {
	return RunToken{slot: input.Slot, revision: input.Revision, generation: input.Generation}
}

func (t RunToken) Slot() QuerySlot    { return t.slot }
func (t RunToken) Revision() Revision { return t.revision }
func (t RunToken) Generation() uint64 { return t.generation }

func (t RunToken) Equal(other RunToken) bool {
	return t.slot == other.slot && t.revision.Equal(other.revision) && t.generation == other.generation
}

// QueryOutcome is the unsealed constructor data for a complete run.
type QueryOutcome struct {
	Token      RunToken
	Values     []Value
	Diagnostic Diagnostic
}

// QueryResult retains ordered outputs and original effect ownership.
type QueryResult struct {
	token      RunToken
	results    ResultValues
	diagnostic Diagnostic
}

func NewQueryResult(input QueryOutcome) QueryResult {
	return QueryResult{token: input.Token, results: ResultValues{items: append([]Value(nil), input.Values...)}, diagnostic: input.Diagnostic}
}

func (r QueryResult) Token() RunToken                { return r.token }
func (r QueryResult) Values() ResultValues           { return r.results }
func (r QueryResult) Diagnostic() (Diagnostic, bool) { return r.diagnostic, !r.diagnostic.Empty() }
func (r QueryResult) Empty() bool                    { return r.results.Empty() }

type ResultValues struct {
	items []Value
}

func (r ResultValues) ItemCount() int         { return len(r.items) }
func (r ResultValues) Empty() bool            { return len(r.items) == 0 }
func (r ResultValues) At(i int) (Value, bool) { return itemAt(r.items, i) }
