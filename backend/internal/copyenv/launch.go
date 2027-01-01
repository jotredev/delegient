package copyenv

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// launchPath is the preview configuration (previewserver.ConfigPath).
const launchPath = ".delegient/launch.json"

// launchRefs finds the local ports the preview configurations of root name: the
// port of each one, which counts as a PORT, and the local addresses in its url
// and env. Every plan reads them, so a terminal, an agent, a script and a
// preview of one copy reserve the same ports, and one that is gone from the
// file is no longer held. A missing or broken file names none.
func launchRefs(ctx context.Context, root string) []ref {
	data, reason := readEnvFile(ctx, root, launchPath)
	if reason != "" {
		return nil
	}
	var file struct {
		Configurations []struct {
			Port int               `json:"port"`
			URL  string            `json:"url"`
			Env  map[string]string `json:"env"`
		} `json:"configurations"`
	}
	if json.Unmarshal([]byte(data), &file) != nil {
		return nil
	}
	var found []ref
	for _, c := range file.Configurations {
		port := ""
		if c.Port > 0 && c.Port <= maxPort {
			port = strconv.Itoa(c.Port)
			found = append(found, refs("PORT", port)...)
		}
		found = append(found, refs("URL", strings.ReplaceAll(c.URL, "${PORT}", port))...)
		for name, text := range c.Env {
			found = append(found, refs(name, strings.ReplaceAll(text, "${PORT}", port))...)
		}
	}
	return found
}

// Rewrite moves the ports of one variable by moved, a plan's Moved or a
// preview's variation of it. A number the plan did not move is left alone where
// it belongs to a service.
func (p Plan) Rewrite(name, text string, moved map[int]int) string {
	apply := map[int]int{}
	for _, r := range refs(name, text) {
		if to, ok := moved[r.port]; ok && (r.kind != kindService || p.Moved[r.port] != 0) {
			apply[r.port] = to
		}
	}
	return rewrite(name, text, apply)
}
