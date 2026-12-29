package sessionmanager

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// A mismatch alone is never proof: only the coordinator's exact native identity
// may introduce an independent context. These lookups do not transfer ownership.
func (m *Manager) chatProviderTransition(ctx context.Context, rec domain.SessionRecord) (*domain.SessionInterfaceTransition, error) {
	store, ok := m.store.(chatProviderOwnershipStore)
	if !ok || rec.Metadata.ProviderConversationID == "" || domain.NormalizeSessionMode(rec.Mode) != domain.SessionModeChat {
		return nil, nil
	}
	transition, found, err := store.GetLatestSessionInterfaceTransition(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	if !found || transition.SessionID != rec.ID || transition.SourceMode != domain.SessionModeTUI ||
		transition.TargetMode != domain.SessionModeChat || transition.NativeConversationID != rec.Metadata.ProviderConversationID {
		return nil, nil
	}
	return &transition, nil
}

func (m *Manager) prepareLiveChatProviderHandoff(ctx context.Context, rec domain.SessionRecord) (*domain.ChatProviderHandoff, error) {
	transition, err := m.chatProviderTransition(ctx, rec)
	if err != nil || transition == nil {
		return nil, err
	}
	if transition.Phase != domain.SessionInterfaceTransitionTargetStarting && transition.Phase != domain.SessionInterfaceTransitionActivating {
		return nil, nil
	}
	store, ok := m.store.(chatProviderOwnershipStore)
	if !ok {
		return nil, errors.New("native handoff requires conversation ownership storage")
	}
	conversation, err := store.ConversationForSession(ctx, rec.ID)
	if errors.Is(err, domain.ErrNoConversation) {
		return nil, nil // first Chat use for this session
	}
	if err != nil {
		return nil, err
	}
	if conversation.SessionID != rec.ID {
		return nil, fmt.Errorf("conversation %s is owned by another session", conversation.ID)
	}
	return reserveChatProviderHandoff(ctx, store, rec, *transition, conversation)
}

// Recovery may repair only this session's history, never adopt a successor's.
func (m *Manager) prepareRecoveredChatProviderHandoff(ctx context.Context, rec domain.SessionRecord) (*domain.ChatProviderHandoff, error) {
	if !rec.IsTerminated {
		return nil, nil
	}
	transition, err := m.chatProviderTransition(ctx, rec)
	if err != nil || transition == nil {
		return nil, err
	}
	if transition.Phase != domain.SessionInterfaceTransitionCompleted {
		return nil, nil
	}
	store, ok := m.store.(chatProviderOwnershipStore)
	if !ok {
		return nil, errors.New("native handoff recovery requires conversation ownership storage")
	}
	conversation, err := store.ConversationForSession(ctx, rec.ID)
	if err != nil {
		return nil, err
	}
	if conversation.SessionID != rec.ID {
		return nil, fmt.Errorf("project conversation %s is owned by another session", conversation.ID)
	}
	return reserveChatProviderHandoff(ctx, store, rec, *transition, conversation)
}

func reserveChatProviderHandoff(ctx context.Context, store chatProviderOwnershipStore, rec domain.SessionRecord, transition domain.SessionInterfaceTransition, conversation domain.ConversationRecord) (*domain.ChatProviderHandoff, error) {
	branch, err := store.ConversationBranch(ctx, conversation.ID, conversation.ActiveBranchID)
	if err != nil {
		return nil, err
	}
	// A project root's session_id records the orchestrator that created it; after
	// a rebind the conversation's current session owns that root.
	owned := branch.SessionID == rec.ID || (conversation.Scope == domain.ConversationScopeProject &&
		branch.ParentBranchID == "" && conversation.SessionID == rec.ID)
	if owned && branch.ProviderConversationID == rec.Metadata.ProviderConversationID {
		return nil, nil // also makes retry after a committed boundary idempotent
	}
	if branch.SessionID == "" || branch.ProviderConversationID == "" {
		if conversation.LatestSequence > 0 || conversation.SessionID != rec.ID {
			return nil, errors.New("cannot prove ownership of the previous Chat history")
		}
		return nil, nil // positively unused root needs no context boundary
	}
	return &domain.ChatProviderHandoff{
		BoundaryID:     interfaceTransitionProviderBoundaryID(transition.ID),
		ConversationID: conversation.ID, PreviousSessionID: conversation.SessionID,
		PreviousBranchID: branch.ID, PreviousSequence: conversation.LatestSequence,
		ExpectedControllerOwner: rec.ControllerOwner(),
	}, nil
}

type orchestratorChatStore interface {
	TransferOrchestratorConversation(context.Context, domain.SessionID, domain.SessionID, time.Time) error
	ReturnOrchestratorConversation(context.Context, domain.SessionID, domain.SessionID, time.Time) error
}

// inheritOrchestratorChat moves the chat of the orchestrator cfg replaces to the
// new session and reports whether it moved. A failure leaves the history with
// the retired session and does not fail the spawn, which would leave the project
// without the replacement.
func (m *Manager) inheritOrchestratorChat(ctx context.Context, cfg ports.SpawnConfig, id domain.SessionID) bool {
	if cfg.ReplacesSessionID == "" || cfg.Kind != domain.KindOrchestrator {
		return false
	}
	store, ok := m.store.(orchestratorChatStore)
	if !ok {
		return false
	}
	err := store.TransferOrchestratorConversation(ctx, cfg.ReplacesSessionID, id, m.clock())
	if err != nil && !errors.Is(err, domain.ErrNoConversation) {
		m.logger.Warn("spawn: replaced orchestrator's chat was not carried over",
			"sessionID", id, "replaces", cfg.ReplacesSessionID, "error", err)
	}
	return err == nil
}

// returnOrchestratorChat undoes inheritOrchestratorChat for a successor that
// failed to start, so a retry finds the history where it was.
func (m *Manager) returnOrchestratorChat(ctx context.Context, cfg ports.SpawnConfig, id domain.SessionID) {
	store, ok := m.store.(orchestratorChatStore)
	if !ok {
		return
	}
	cleanupCtx, cancel := spawnRollbackContext(ctx)
	defer cancel()
	if err := store.ReturnOrchestratorConversation(cleanupCtx, id, cfg.ReplacesSessionID, m.clock()); err != nil {
		m.logger.Error("spawn: return chat to the replaced orchestrator",
			"sessionID", id, "replaces", cfg.ReplacesSessionID, "error", err)
	}
}

// adoptRetiredOrchestratorChat gives an orchestrator that owns no chat the one
// of the project's newest terminated orchestrator, as a project with a single
// orchestrator always continued its history. With another orchestrator live it
// does nothing. Failures are logged: the session then starts an empty chat.
func (m *Manager) adoptRetiredOrchestratorChat(ctx context.Context, rec domain.SessionRecord) {
	if rec.Kind != domain.KindOrchestrator || rec.IsTerminated {
		return
	}
	store, ok := m.store.(orchestratorChatStore)
	if !ok {
		return
	}
	sessions, err := m.store.ListSessions(ctx, rec.ProjectID)
	if err != nil {
		m.logger.Warn("chat: look for a retired orchestrator's chat", "sessionID", rec.ID, "error", err)
		return
	}
	var retired []domain.SessionRecord
	for _, other := range sessions {
		if other.ID == rec.ID || other.Kind != domain.KindOrchestrator {
			continue
		}
		if !other.IsTerminated {
			return
		}
		if other.MovedTo == nil {
			retired = append(retired, other)
		}
	}
	slices.SortFunc(retired, func(a, b domain.SessionRecord) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	for _, previous := range retired {
		err := store.TransferOrchestratorConversation(ctx, previous.ID, rec.ID, m.clock())
		if errors.Is(err, domain.ErrNoConversation) {
			continue
		}
		if err != nil && !errors.Is(err, domain.ErrConversationOwned) {
			m.logger.Warn("chat: retired orchestrator's chat was not carried over",
				"sessionID", rec.ID, "from", previous.ID, "error", err)
		}
		return
	}
}

// successorOf follows an orchestrator replaced while this daemon runs to the one
// that continues it, so a spawn still naming the retired one (a queued entry
// already being started) joins the successor. Stored queued entries are
// re-pointed by the store, so nothing needs to survive a restart.
func (m *Manager) successorOf(id domain.SessionID) domain.SessionID {
	for {
		next, _ := m.orchestratorSuccessors.Load(id)
		successor, ok := next.(domain.SessionID)
		if !ok {
			return id
		}
		id = successor
	}
}
