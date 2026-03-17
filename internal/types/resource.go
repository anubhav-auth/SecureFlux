package types

// Resource represents a source entity (Table, Collection, Topic, File).
type Resource struct {
	Name     string
	Type     string            // "table", "collection", "topic", "file"
	Metadata map[string]string // Adapter-specific metadata
}

// Dependency represents a relationship between two resources.
type Dependency struct {
	From string // Name of the dependent resource (Child)
	To   string // Name of the dependency resource (Parent)
	Type string // "foreign_key", "implicit", "explicit"
}

// FieldType represents the data type of a field in a schema.
type FieldType struct {
	Name         string
	DataType     string // Original DB type (e.g., "VARCHAR(255)")
	IsNullable   bool
	IsPrimaryKey bool
}

// Schema describes the structure of a Resource.
type Schema struct {
	ResourceName string
	Fields       map[string]FieldType
	Constraints  []string // List of constraint definitions (optional)
	SourceSystem string   // Source database dialect (e.g., "postgres", "mysql", "sqlite")
}
