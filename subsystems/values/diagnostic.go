package values

// DiagnosticData describes an error in the codec's coordinate space.
type DiagnosticData struct {
	Message string
	Offset  int
	Line    int
	Column  int
}

type Diagnostic struct {
	data DiagnosticData
}

func NewDiagnostic(input DiagnosticData) Diagnostic { return Diagnostic{data: input} }
func (d Diagnostic) Message() string                { return d.data.Message }
func (d Diagnostic) Offset() int                    { return d.data.Offset }
func (d Diagnostic) Line() int                      { return d.data.Line }
func (d Diagnostic) Column() int                    { return d.data.Column }
func (d Diagnostic) Empty() bool                    { return d.data.Message == "" }
