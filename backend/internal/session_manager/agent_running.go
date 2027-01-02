package sessionmanager

import (
	"context"
	"errors"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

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
