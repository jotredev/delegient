package copyenv

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Overrides a person sets per variable name.
const (
	OverrideMove = "move"
	OverrideKeep = "keep"
)

const (
	minPort = 1024
	maxPort = 65535
)

// knownServicePorts belong to databases, queues and other local services. A
// number here is left alone unless the project calls it PORT.
var knownServicePorts = []int{
	1025, 1433, 1521, 2181, 3306, 4222, 5432, 5433, 5672, 6333, 6379, 6380, 7700,
	8025, 9000, 9001, 9042, 9092, 9200, 9300, 11211, 11434, 15672, 27017, 27018,
}

// serviceWords name a service that is not the project's own.
var serviceWords = map[string]bool{
	"DB": true, "DATABASE": true, "SQL": true, "POSTGRES": true, "POSTGRESQL": true, "PG": true, "PGPORT": true,
	"MYSQL": true, "MARIADB": true, "MONGO": true, "MONGODB": true, "REDIS": true, "VALKEY": true, "CACHE": true,
	"RABBIT": true, "RABBITMQ": true, "AMQP": true, "QUEUE": true, "BROKER": true, "KAFKA": true, "NATS": true,
	"ELASTIC": true, "ELASTICSEARCH": true, "OPENSEARCH": true, "MEILI": true, "MEILISEARCH": true, "QDRANT": true,
	"MINIO": true, "S3": true, "SMTP": true, "MAIL": true, "MAILHOG": true, "MAILPIT": true,
	"MEMCACHE": true, "MEMCACHED": true, "CLICKHOUSE": true, "SUPABASE": true,
	// AI providers, gateways, proxies and collectors the agents themselves use.
	"ANTHROPIC": true, "OPENAI": true, "OLLAMA": true, "GEMINI": true, "OPENROUTER": true, "LITELLM": true,
	"LLM": true, "PROXY": true, "OTEL": true, "OTLP": true,
}

var serviceSchemes = regexp.MustCompile(`(?i)^(jdbc:)?(postgres|postgresql|mysql|mariadb|mongodb(\+srv)?|redis|rediss|valkey|amqp|amqps|kafka|nats|smtp|smtps|memcached|clickhouse|sqlserver)([+:]|$)`)

// localAddress matches one address on this machine: groups are the scheme, the
// user and password, and the port.
var localAddress = regexp.MustCompile(`(?i)^(?:([a-z][a-z0-9+.:-]*)://([^/?#]*@)?)?(?:localhost|127(?:\.\d{1,3}){3}|0\.0\.0\.0|\[::1\]|(?:[a-z0-9-]+\.)+localhost):(\d{1,5})(?:[/?#]|$)`)

var portName = regexp.MustCompile(`(?i)(^|_)PORT$`)

type kind int

const (
	kindNeutral kind = iota // follows what the number's other uses say
	kindApp
	kindService
)

// ref is one local port written in a variable's value, at value[start:end].
type ref struct {
	name       string
	port       int
	start, end int
	kind       kind
	bare       bool // the variable is PORT itself
}

func serviceName(name string) bool {
	for _, word := range strings.Split(strings.ToUpper(name), "_") {
		if serviceWords[word] {
			return true
		}
	}
	return false
}

func parsePort(text string) (int, bool) {
	if text == "" || strings.TrimLeft(text, "0123456789") != "" {
		return 0, false
	}
	port, err := strconv.Atoi(text)
	return port, err == nil && port > 0 && port <= maxPort
}

// refs finds the local ports of a variable: a port number in PORT or *_PORT,
// and local addresses, alone or in a comma-separated list.
func refs(name, text string) []ref {
	if portName.MatchString(name) {
		if port, ok := parsePort(text); ok {
			r := ref{name: name, port: port, end: len(text), kind: kindApp, bare: strings.EqualFold(name, "PORT")}
			if serviceName(name) {
				r.kind = kindService
			}
			return []ref{r}
		}
	}
	var found []ref
	offset := 0
	for _, element := range strings.Split(text, ",") {
		// The same whitespace rule as the match below, or the offsets drift.
		start := offset + len(element) - len(strings.TrimLeftFunc(element, unicode.IsSpace))
		offset += len(element) + 1
		m := localAddress.FindStringSubmatchIndex(strings.TrimSpace(element))
		if m == nil {
			continue
		}
		trimmed := strings.TrimSpace(element)
		port, ok := parsePort(trimmed[m[6]:m[7]])
		if !ok {
			continue
		}
		scheme := ""
		if m[2] >= 0 {
			scheme = strings.ToLower(trimmed[m[2]:m[3]])
		}
		r := ref{name: name, port: port, start: start + m[6], end: start + m[7], kind: kindNeutral}
		switch {
		case serviceSchemes.MatchString(scheme) || serviceName(name):
			r.kind = kindService
		case m[4] < 0 && (scheme == "" || scheme == "http" || scheme == "https" || scheme == "ws" || scheme == "wss"):
			r.kind = kindApp
		}
		found = append(found, r)
	}
	return found
}

// decision is what happens to one port number, wherever it is written.
type decision struct {
	// keep says the person marked the number Do not move.
	keep     bool
	move     bool
	conflict bool // the project's variables contradict each other
}

// decide settles each port number once, so every variable that uses it agrees.
func decide(all []ref, overrides map[string]string) map[int]decision {
	type uses struct{ bare, app, service, move, keep bool }
	byPort := map[int]*uses{}
	for _, r := range all {
		u := byPort[r.port]
		if u == nil {
			u = &uses{}
			byPort[r.port] = u
		}
		u.bare = u.bare || r.bare
		u.app = u.app || r.kind == kindApp
		u.service = u.service || r.kind == kindService
		u.move = u.move || overrides[r.name] == OverrideMove
		u.keep = u.keep || overrides[r.name] == OverrideKeep
	}
	out := make(map[int]decision, len(byPort))
	for port, u := range byPort {
		d := decision{keep: u.keep}
		switch {
		case port < minPort || u.keep:
		case u.move:
			d.move = true
		case u.service:
			d.conflict = u.app
		case !u.bare && slices.Contains(knownServicePorts, port):
		default:
			d.move = u.app
		}
		out[port] = d
	}
	return out
}

// rewrite changes only the digits of the moved ports in a value.
func rewrite(name, text string, moved map[int]int) string {
	found := refs(name, text)
	sort.Slice(found, func(i, j int) bool { return found[i].start > found[j].start })
	for _, r := range found {
		if to, ok := moved[r.port]; ok {
			text = text[:r.start] + strconv.Itoa(to) + text[r.end:]
		}
	}
	return text
}
