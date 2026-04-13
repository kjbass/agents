package frontmatter

import "strings"

// Document is a parsed markdown file with YAML-style frontmatter.
type Document struct {
	Fields map[string]string // key-value pairs from the frontmatter block
	Body   string            // everything after the closing ---
}

// Parse splits text into frontmatter fields and body. If no valid
// frontmatter is found, all text is returned as the body.
//
// Expected format:
//
//	---
//	key: value
//	another: value
//	---
//
//	Body content here...
func Parse(text string) Document {
	if !strings.HasPrefix(text, "---\n") {
		return Document{Body: text}
	}

	rest := text[4:] // skip opening "---\n"
	end := strings.Index(rest, "\n---\n")
	if end == -1 {
		return Document{Body: text}
	}

	fields := make(map[string]string)
	for _, line := range strings.Split(rest[:end], "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}

	return Document{
		Fields: fields,
		Body:   strings.TrimSpace(rest[end+5:]), // skip "\n---\n"
	}
}
