// Package copyenv gives a session's copy of a project the variables of the main
// folder's .env* files and ports of its own. It only reads those files; their
// values are never written, logged or stored.
package copyenv

import (
	"context"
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
	file    string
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

const (
	// maxExpandedValue bounds one value once its references are resolved.
	maxExpandedValue = 64 << 10
	// maxEnvTotal bounds everything the files give one process. macOS allows
	// about 1 MiB of arguments and environment, shared with the rest of it.
	maxEnvTotal = 512 << 10
	// maxValueWork bounds what resolving one value reads and writes, so a chain
	// that doubles at every step ends without costing the other values theirs;
	// maxExpansionWork bounds a whole scan.
	maxValueWork      = 1 << 20
	maxExpansionWork  = 64 << 20
	maxExpansionDepth = 32
)

// expander resolves references within one scan's budget.
type expander struct {
	ctx         context.Context
	work, value int
}

func (e *expander) spend(n int) bool {
	e.work += n
	e.value += n
	return e.value <= maxValueWork && e.work <= maxExpansionWork
}

// top resolves one assignment of name within its own limit.
func (e *expander) top(name string, v value, scopes []map[string]value) (string, bool) {
	e.value = 0
	return e.expand(v, scopes, map[string]bool{name: true})
}

// expand resolves the references to names the files define, looking in scopes
// in order. Anything else stays as written: a key may contain "$". It is false
// for a value that would pass the limits.
func (e *expander) expand(v value, scopes []map[string]value, seen map[string]bool) (string, bool) {
	if len(v.text) > maxExpandedValue {
		return "", false
	}
	if v.literal || !strings.Contains(v.text, "$") {
		return v.text, true
	}
	// Each step costs something, even one that resolves to nothing.
	if !e.spend(len(v.text)+64) || e.ctx.Err() != nil || len(seen) > maxExpansionDepth {
		return "", false
	}
	var out strings.Builder
	last := 0
	for _, m := range reference.FindAllStringSubmatchIndex(v.text, -1) {
		match := v.text[m[0]:m[1]]
		replacement := match
		if match == `\$` {
			replacement = "$"
		} else {
			// "${NAME}" is the first group, "$NAME" the second; the other is -1.
			start, end := m[2], m[3]
			if start < 0 {
				start, end = m[4], m[5]
			}
			name := v.text[start:end]
			for _, scope := range scopes {
				next, ok := scope[name]
				if !ok || seen[name] {
					continue
				}
				seen[name] = true
				resolved, ok := e.expand(next, scopes, seen)
				delete(seen, name)
				if !ok {
					return "", false
				}
				replacement = resolved
				break
			}
		}
		if !e.spend(len(replacement)) || out.Len()+m[0]-last+len(replacement) > maxExpandedValue {
			return "", false
		}
		out.WriteString(v.text[last:m[0]])
		out.WriteString(replacement)
		last = m[1]
	}
	if out.Len()+len(v.text)-last > maxExpandedValue {
		return "", false
	}
	out.WriteString(v.text[last:])
	return out.String(), true
}
