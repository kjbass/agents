package authz

// Identity represents an authenticated caller. The ID is typically an email.
// Groups are determined by the authentication layer.
type Identity struct {
	ID     string
	Groups []string
}

// ToolAll is a wildcard that grants access to all tools.
const ToolAll = "*"

// Rule grants access to a set of tools for matching identities.
// If both Groups and IDs are empty, the rule matches all identities.
type Rule struct {
	Groups []string // match if identity is in any of these
	IDs    []string // match if identity ID is any of these
	Tools  []string // tool names this rule grants (use ToolAll for all)
}

// Policy is an ordered set of rules that determines tool access.
// Default-deny: only tools explicitly granted by a matching rule are allowed.
// Rules are additive — the union of all matching rules determines access.
type Policy struct {
	Rules []Rule
}

// Allowed returns the subset of available tool names the identity is
// authorized to use.
func (p *Policy) Allowed(id Identity, available []string) []string {
	avail := make(map[string]bool, len(available))
	for _, name := range available {
		avail[name] = true
	}

	seen := make(map[string]bool)
	var allowed []string

	for _, r := range p.Rules {
		if !r.matches(id) {
			continue
		}

		for _, t := range r.Tools {
			if t == ToolAll {
				return available
			}

			if avail[t] && !seen[t] {
				seen[t] = true
				allowed = append(allowed, t)
			}
		}
	}

	return allowed
}

func (r Rule) matches(id Identity) bool {
	if len(r.Groups) == 0 && len(r.IDs) == 0 {
		return true
	}

	for _, rid := range r.IDs {
		if rid == id.ID {
			return true
		}
	}

	for _, rg := range r.Groups {
		for _, ig := range id.Groups {
			if rg == ig {
				return true
			}
		}
	}

	return false
}
