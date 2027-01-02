package sessionmanager

import (
	"context"
	"errors"
	"fmt"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var (
	// ErrAgentRunning refuses a conditional close of a session with an agent.
	ErrAgentRunning = errors.New("an agent is running on the session")
	// ErrAgentStateUnknown refuses one whose agent could not be checked.
	ErrAgentStateUnknown = errors.New("could not tell whether an agent is running")
)

// requireIdle passes a session with no agent on it and none on the way.
func (m *Manager) requireIdle(ctx context.Context, id domain.SessionID) error {
	running, err := m.AgentRunning(ctx, id)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAgentStateUnknown, err)
	}
	rec, err := m.getRecord(ctx, id)
	if err != nil {
		return err
	}
	if running || rec.ProvisionState.IsProvisioning() {
		return ErrAgentRunning
	}
	return nil
}

// AgentRunning reports whether an agent runs on the session now, whatever its
// stored state says: a live Chat controller, or the terminal's runtime. An
// error means that it could not be told.
func (m *Manager) AgentRunning(ctx context.Context, id domain.SessionID) (bool, error) {
	rec, err := m.getRecord(ctx, id)
	if err != nil || rec.IsTerminated {
		return false, err
	}
	if domain.NormalizeSessionMode(rec.Mode) == domain.SessionModeChat {
		return m.chat != nil && m.chat.HasLiveChatController(id), nil
	}
	handle := runtimeHandle(rec.Metadata)
	if handle.ID == "" {
		return false, nil
	}
	alive, err := m.runtime.IsAlive(ctx, handle)
	if errors.Is(err, ports.ErrRuntimeUnavailable) {
		return false, nil
	}
	return alive, err
}
