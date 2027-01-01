// Package copyenv gives a session's copy of a project the variables of the main
// folder's .env* files and ports of its own. It only reads those files; their
// values are never written, logged or stored.
package copyenv

import (
	"regexp"
	"strings"
)

// assignment is dotenv's own line grammar: optional "export", quoted values
// that may span lines, and comments.
var assignment = regexp.MustCompile("(?m)^\\s*(?:export\\s+)?([\\w.-]+)(?:\\s*=\\s*?|:\\s+?)(\\s*'(?:\\\\'|[^'])*'|\\s*\"(?:\\\\\"|[^\"])*\"|\\s*`(?:\\\\`|[^`])*`|[^#\\r\\n]+)?\\s*(?:#.*)?$")

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// value is one assignment before "${NAME}" references are resolved.
type value struct {
	text    string
	literal bool // single-quoted: never expanded
}

func parseDotenv(data string) map[string]value {
	data = strings.TrimPrefix(data, "\ufeff")
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	out := map[string]value{}
	for _, m := range assignment.FindAllStringSubmatch(data, -1) {
		name, raw := m[1], strings.TrimSpace(m[2])
		if !envName.MatchString(name) {
			continue
		}
		v := value{text: raw}
		if len(raw) >= 2 {
			if q := raw[0]; (q == '\'' || q == '"' || q == '`') && raw[len(raw)-1] == q {
				v.text = raw[1 : len(raw)-1]
				v.literal = q == '\''
				if q == '"' {
					v.text = strings.ReplaceAll(strings.ReplaceAll(v.text, `\n`, "\n"), `\r`, "\r")
				}
			}
		}
		out[name] = v
	}
	return out
}

var reference = regexp.MustCompile(`\\\$|\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?-[^{}]*)?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// expand resolves the references to names the files define, looking in scopes
// in order. Anything else stays as written: a key may contain "$".
func expand(v value, scopes []map[string]value, seen map[string]bool) string {
	if v.literal || !strings.Contains(v.text, "$") {
		return v.text
	}
	return reference.ReplaceAllStringFunc(v.text, func(match string) string {
		if match == `\$` {
			return "$"
		}
		m := reference.FindStringSubmatch(match)
		name := m[1] + m[2]
		if seen[name] {
			return match
		}
		for _, scope := range scopes {
			if next, ok := scope[name]; ok {
				seen[name] = true
				out := expand(next, scopes, seen)
				delete(seen, name)
				return out
			}
		}
		return match
	})
}
