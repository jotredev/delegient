package previewserver

import (
	"context"
	"maps"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/copyenv"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// CopyEnv plans the environment of a session's copy of a project.
type CopyEnv interface {
	ForCopy(ctx context.Context, id domain.ProjectID, dir string) (copyenv.Plan, error)
}

// SetCopyEnv gives a copy's previews its ports. Call it before serving.
func (m *Manager) SetCopyEnv(c CopyEnv) { m.copyEnv = c }

// copyPlanTimeout bounds working out a copy's ports; the preview then starts
// with them unmoved.
const copyPlanTimeout = 5 * time.Second

var writtenNumbers = regexp.MustCompile(`\d+`)

// previewPorts is how one preview of a copy uses the copy's ports.
type previewPorts struct {
	plan copyenv.Plan
	// own is the server's port as the configuration writes it: port, or the
	// number in url without one. Zero when neither names one.
	own int
	// follows says own can move: the command takes its port from ${PORT}, or
	// the configuration allows another one, and does not write the number.
	follows bool
	// written are the numbers typed in the command, which stay put everywhere.
	written []int
}

// copyPorts plans a preview of the copy at dir, its root. An empty project, the
// main folder and a failed plan leave everything as configured.
func (m *Manager) copyPorts(ctx context.Context, project domain.ProjectID, dir string, cfg Configuration) previewPorts {
	p := previewPorts{own: cfg.Port}
	if m.copyEnv == nil || project == "" {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, copyPlanTimeout)
	defer cancel()
	plan, err := m.copyEnv.ForCopy(ctx, project, dir)
	if err == nil {
		err = plan.RegistryErr
	}
	if err != nil {
		m.log.Warn("preview ports not moved", "projectID", project, "error", err)
		return p
	}
	p.plan = plan
	if len(plan.Conflicts) > 0 {
		// The offset stays, so what cites these ports may reach another copy.
		m.log.Warn("preview cites ports another copy reserved", "projectID", project, "ports", plan.Conflicts)
	}
	command := append([]string{cfg.RuntimeExecutable}, cfg.RuntimeArgs...)
	for _, digits := range writtenNumbers.FindAllString(strings.Join(command, " "), -1) {
		if n, err := strconv.Atoi(digits); err == nil {
			p.written = append(p.written, n)
		}
	}
	if p.own == 0 {
		if parsed, err := url.Parse(cfg.URL); err == nil {
			p.own, _ = strconv.Atoi(parsed.Port())
		}
		return p
	}
	takesPort := cfg.AutoPort || strings.Contains(strings.Join(command, " "), "${PORT}")
	for _, value := range cfg.Env {
		takesPort = takesPort || strings.Contains(value, "${PORT}")
	}
	p.follows = takesPort
	for _, n := range p.written {
		p.follows = p.follows && n != p.own
	}
	return p
}

// preferred is the port to try first.
func (p previewPorts) preferred(cfg Configuration) int {
	if to := p.plan.Moved[cfg.Port]; p.follows && to != 0 {
		return to
	}
	return cfg.Port
}

// apply returns cfg and the project environment as a server on port receives
// them: every address and port variable follows the copy's ports, whatever
// cites the server's own port follows the one chosen, or stays with it when it
// cannot move. added are the port variables only a .env file names.
func (p previewPorts) apply(cfg Configuration, projectEnv map[string]string, port int) (Configuration, map[string]string, map[string]string) {
	if !p.plan.Copy {
		return cfg, projectEnv, nil
	}
	moved := maps.Clone(p.plan.Moved)
	if moved == nil {
		moved = map[int]int{}
	}
	for _, n := range p.written {
		delete(moved, n)
	}
	switch {
	case p.own == 0:
	case p.follows && port != p.own:
		moved[p.own] = port
	default:
		delete(moved, p.own)
	}
	rewriteAll := func(env map[string]string) map[string]string {
		out := maps.Clone(env)
		for name, value := range out {
			out[name] = p.plan.Rewrite(name, value, moved)
		}
		return out
	}
	cfg.URL = p.plan.Rewrite("URL", cfg.URL, moved)
	cfg.Env = rewriteAll(cfg.Env)
	added := map[string]string{}
	for name, value := range p.plan.EnvPorts {
		_, configured := projectEnv[name]
		_, launched := cfg.Env[name]
		if to := p.plan.Rewrite(name, value, moved); to != value && !configured && !launched {
			added[name] = to
		}
	}
	return cfg, rewriteAll(projectEnv), added
}
