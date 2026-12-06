package daemon

import (
	"context"
	"errors"
	"log/slog"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	automationobserver "github.com/aoagents/agent-orchestrator/backend/internal/observe/automations"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	automationsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/automation"
	chatsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/chat"
	sessionsvc "github.com/aoagents/agent-orchestrator/backend/internal/service/session"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite"
)

// startAutomations repairs crash-interrupted durable state before launching the
// cadence-only observer. Reconciliation is best effort so one malformed legacy
// row cannot prevent daemon readiness.
func startAutomations(ctx context.Context, store *sqlite.Store, sessions *sessionsvc.Service, chat *chatsvc.Service, telemetry ports.EventSink, logger *slog.Logger) (*automationsvc.Service, <-chan struct{}) {
	service := automationsvc.New(automationsvc.Deps{Store: store, Spawner: automationSessions{sessions, chat}, Telemetry: telemetry})
	if err := service.Reconcile(ctx); err != nil {
		logger.Warn("automation startup reconciliation completed with errors", "err", err)
	}
	observer := automationobserver.New(service, automationobserver.Config{Logger: logger})
	return service, observer.Start(ctx)
}

type automationSessions struct {
	*sessionsvc.Service
	chat *chatsvc.Service
}

func (s automationSessions) ResumeAgent(ctx context.Context, id domain.SessionID) error {
	_, err := s.Service.ResumeAgent(ctx, id)
	return err
}

func (s automationSessions) SendWithClientMessageID(ctx context.Context, id domain.SessionID, message, clientMessageID string) error {
	_, err := s.chat.RelaySessionChatTurn(ctx, id, message, clientMessageID, ports.MessageDeliveryOptions{})
	if !errors.Is(err, chatsvc.ErrNoController) {
		return err
	}
	// Startup can leave a recoverable chat idle on disk without a controller.
	if err := s.ResumeAgent(ctx, id); err != nil {
		var apiError *apierr.Error
		if !errors.As(err, &apiError) || apiError.Code != "AGENT_NOT_EXITED" {
			return err
		}
	}
	_, err = s.chat.RelaySessionChatTurn(ctx, id, message, clientMessageID, ports.MessageDeliveryOptions{})
	if errors.Is(err, chatsvc.ErrNoController) {
		return apierr.Conflict("CHAT_CONTROLLER_NOT_READY", "The automation chat controller is not ready", nil)
	}
	return err
}
