package values

// Step describes one operation in the declarative pipeline format.
type Step struct {
	Kind          string   `json:"kind"`
	Paths         []Path   `json:"paths,omitempty"`
	Path          Path     `json:"path,omitempty"`
	Grain         Path     `json:"grain,omitempty"`
	Fields        []string `json:"fields,omitempty"`
	Cross         bool     `json:"cross,omitempty"`
	Inner         bool     `json:"inner,omitempty"`
	Desc          bool     `json:"desc,omitempty"`
	PreserveEmpty bool     `json:"preserveEmpty,omitempty"`
	Field         string   `json:"field,omitempty"`
	Name          string   `json:"name,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	Query         string   `json:"query,omitempty"`
}

// RecipeInput is the version and sequence shared by evaluation and synthesis.
type RecipeInput struct {
	Version string
	Steps   []Step
}

// JSONCodec is the composition port for the single ordered JSON codec.
type JSONCodec struct {
	Encode func(Value) ([]byte, error)
	Decode func(string) (Value, error)
}

// TransformInput binds the original document and its recipe.
type TransformInput struct {
	Root     Value
	Revision Revision
	Recipe   RecipeInput
	JSON     JSONCodec
}

// RelationInput describes shallow table projection or a field/grain plan.
type RelationInput struct {
	Root         Value
	Revision     Revision
	Shallow      bool
	Fields       []Path
	Grain        Path
	Cross, Inner bool
}
