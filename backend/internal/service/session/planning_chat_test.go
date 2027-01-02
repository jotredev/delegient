package session

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type closedPlanningChat struct{ renamed []domain.SessionID }

var errChatImplemented = errors.New("implemented")

func (*closedPlanningChat) RequireOpenChat(context.Context, domain.SessionID) error {
	return errChatImplemented
}

func (*closedPlanningChat) HoldLaunch(context.Context, domain.SessionID) (func(), error) {
	return func() {}, nil
}

func (c *closedPlanningChat) ChatRenamed(_ context.Context, id domain.SessionID) error {
	c.renamed = append(c.renamed, id)
	return nil
}

func TestAClosedPlanningChatCannotBeReopenedOrSentTo(t *testing.T) {
	st := newFakeStore()
	st.sessions["plan-1"] = domain.SessionRecord{ID: "plan-1", Kind: domain.KindPlanner}
	chats := &closedPlanningChat{}
	// No manager: reaching it would panic.
	svc := &Service{store: st}
	svc.SetPlanningChats(chats)
	ctx := context.Background()
	for name, act := range map[string]func() error{
		"restore": func() error { _, err := svc.Restore(ctx, "plan-1"); return err },
		"resume":  func() error { _, err := svc.ResumeAgent(ctx, "plan-1"); return err },
		"send":    func() error { return svc.Send(ctx, "plan-1", "hola", nil) },
		"send with options": func() error {
			return svc.SendWithOptions(ctx, "plan-1", "hola", nil, ports.MessageDeliveryOptions{})
		},
	} {
		if err := act(); !errors.Is(err, errChatImplemented) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := svc.Rename(ctx, "plan-1", "Nombre"); err != nil {
		t.Fatal(err)
	}
	if len(chats.renamed) != 1 || chats.renamed[0] != "plan-1" {
		t.Fatalf("renamed = %v", chats.renamed)
	}
}

var errLaunchReplaced = errors.New("replaced")

// replacedLaunch is a plan's session that was launched again.
type replacedLaunch struct{ closedPlanningChat }

func (*replacedLaunch) RequireOpenChat(context.Context, domain.SessionID) error { return nil }

func (*replacedLaunch) HoldLaunch(context.Context, domain.SessionID) (func(), error) {
	return nil, errLaunchReplaced
}

func TestAReplacedPlanSessionIsNotRestoredOrResumed(t *testing.T) {
	// No manager: reaching it would panic.
	svc := &Service{store: newFakeStore()}
	svc.SetPlanningChats(&replacedLaunch{})
	ctx := context.Background()
	if _, err := svc.Restore(ctx, "w-1"); !errors.Is(err, errLaunchReplaced) {
		t.Errorf("restore = %v", err)
	}
	if _, err := svc.ResumeAgent(ctx, "w-1"); !errors.Is(err, errLaunchReplaced) {
		t.Errorf("resume = %v", err)
	}
	if err := svc.ResumeHoldingLaunch(ctx, "w-1", func(context.Context) error {
		t.Error("resumed a replaced session")
		return nil
	}); !errors.Is(err, errLaunchReplaced) {
		t.Errorf("resume while switching = %v", err)
	}
}
