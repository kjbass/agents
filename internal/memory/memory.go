package memory

import "context"

// Type classifies what kind of memory an entry is.
type Type string

const (
	TypeUser      Type = "user"
	TypeFeedback  Type = "feedback"
	TypeProject   Type = "project"
	TypeReference Type = "reference"
)

// Entry is a single memory record.
type Entry struct {
	Name        string
	Description string
	Type        Type
	Content     string
}

// Memory is the interface for storing and retrieving agent memories.
// List returns a lightweight index (no Content). Get searches and returns
// full entries. Write stores a new entry.
type Memory interface {
	List(ctx context.Context) ([]Entry, error)
	Get(ctx context.Context, query string) ([]Entry, error)
	Write(ctx context.Context, entry Entry) error
}
