package copyenv

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// launchPath is the preview configuration (previewserver.ConfigPath).
const launchPath = ".delegient/launch.json"

// LaunchConfig is what of one preview configuration decides where its server's
// port goes.
type LaunchConfig struct {
	RuntimeExecutable string            `json:"runtimeExecutable"`
	RuntimeArgs       []string          `json:"runtimeArgs"`
	Port              int               `json:"port"`
	AutoPort          bool              `json:"autoPort"`
	URL               string            `json:"url"`
	Env               map[string]string `json:"env"`
}

var writtenNumbers = regexp.MustCompile(`\d+`)

func (c LaunchConfig) command() string {
	return strings.Join(append([]string{c.RuntimeExecutable}, c.RuntimeArgs...), " ")
}

// Written are the numbers typed in the command, which its preview cannot move.
func (c LaunchConfig) Written() []int {
	var found []int
	for _, digits := range writtenNumbers.FindAllString(c.command(), -1) {
		if n, err := strconv.Atoi(digits); err == nil {
			found = append(found, n)
		}
	}
	return found
}

// OwnPort is the port the server listens on as configured (port, or the number
// in url without one, zero when neither names one) and whether it can move with
// the copy: the command or env takes it from ${PORT}, or autoPort allows
// another one, and the command does not write the number. The plan of a copy and
// its previews both go by this.
func (c LaunchConfig) OwnPort() (port int, movable bool) {
	if c.Port == 0 {
		if parsed, err := url.Parse(c.URL); err == nil {
			port, _ = strconv.Atoi(parsed.Port())
		}
		return port, false
	}
	movable = c.AutoPort || strings.Contains(c.command(), "${PORT}")
	for _, value := range c.Env {
		movable = movable || strings.Contains(value, "${PORT}")
	}
	return c.Port, movable && !slices.Contains(c.Written(), c.Port)
}

// launchPorts reads the preview configurations of root. found are the local
// ports that can move with a copy: each movable own port, which counts as a
// PORT, and the local addresses in url and env. fixed are the own ports that
// stay as written; a configuration citing one does not make it movable. Every
// plan reads them, so a terminal, an agent, a script and a preview of one copy
// hold the same ports, and one that is gone from the file is no longer held. A
// missing or broken file names none.
func launchPorts(ctx context.Context, root string) (found []ref, fixed []int) {
	data, reason := readEnvFile(ctx, root, launchPath)
	if reason != "" {
		return nil, nil
	}
	var file struct {
		Configurations []LaunchConfig `json:"configurations"`
	}
	if json.Unmarshal([]byte(data), &file) != nil {
		return nil, nil
	}
	movable := map[int]bool{}
	var cited []ref
	for _, c := range file.Configurations {
		own, moves := c.OwnPort()
		switch {
		case own <= 0 || own > maxPort:
		case moves:
			movable[own] = true
			found = append(found, refs("PORT", strconv.Itoa(own))...)
		default:
			fixed = append(fixed, own)
		}
		port := ""
		if c.Port > 0 && c.Port <= maxPort {
			port = strconv.Itoa(c.Port)
		}
		cited = append(cited, refs("URL", strings.ReplaceAll(c.URL, "${PORT}", port))...)
		for name, text := range c.Env {
			cited = append(cited, refs(name, strings.ReplaceAll(text, "${PORT}", port))...)
		}
	}
	for _, r := range cited {
		if movable[r.port] || !slices.Contains(fixed, r.port) {
			found = append(found, r)
		}
	}
	slices.Sort(fixed)
	return found, slices.Compact(fixed)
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
