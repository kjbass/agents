package memory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kjbass/agents/internal/frontmatter"
)

// File is a file-based Memory implementation. Each entry is stored as a
// markdown file with YAML frontmatter in the given directory.
type File struct {
	dir string
}

func NewFile(dir string) (*File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create memory directory: %w", err)
	}
	return &File{dir: dir}, nil
}

// List returns all memory entries with metadata only (no Content).
func (f *File) List(_ context.Context) ([]Entry, error) {
	entries, err := f.readAll()
	if err != nil {
		return nil, err
	}

	// Strip content — List is for the lightweight index only.
	for i := range entries {
		entries[i].Content = ""
	}

	return entries, nil
}

// Get searches memories by substring match against name, description,
// and content. Returns full entries including content.
func (f *File) Get(_ context.Context, query string) ([]Entry, error) {
	all, err := f.readAll()
	if err != nil {
		return nil, err
	}

	query = strings.ToLower(query)
	var matches []Entry
	for _, e := range all {
		if strings.Contains(strings.ToLower(e.Name), query) ||
			strings.Contains(strings.ToLower(e.Description), query) ||
			strings.Contains(strings.ToLower(e.Content), query) {
			matches = append(matches, e)
		}
	}

	return matches, nil
}

// Write stores a new memory entry as a markdown file with frontmatter.
func (f *File) Write(_ context.Context, entry Entry) error {
	filename := slug(entry.Name) + ".md"
	path := filepath.Join(f.dir, filename)

	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: " + entry.Name + "\n")
	b.WriteString("description: " + entry.Description + "\n")
	b.WriteString("type: " + string(entry.Type) + "\n")
	b.WriteString("---\n\n")
	b.WriteString(entry.Content)

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func (f *File) readAll() ([]Entry, error) {
	files, err := filepath.Glob(filepath.Join(f.dir, "*.md"))
	if err != nil {
		return nil, fmt.Errorf("list memory files: %w", err)
	}

	entries := make([]Entry, 0, len(files))
	for _, path := range files {
		entry, err := parseMemoryFile(path)
		if err != nil {
			continue // skip malformed files
		}
		entries = append(entries, entry)
	}

	return entries, nil
}

func parseMemoryFile(path string) (Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Entry{}, err
	}

	doc := frontmatter.Parse(string(data))

	return Entry{
		Name:        doc.Fields["name"],
		Description: doc.Fields["description"],
		Type:        Type(doc.Fields["type"]),
		Content:     doc.Body,
	}, nil
}

// slug converts a name to a filename-safe string.
func slug(name string) string {
	s := strings.ToLower(name)
	s = strings.ReplaceAll(s, " ", "-")
	// Remove anything that isn't alphanumeric or hyphen.
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
