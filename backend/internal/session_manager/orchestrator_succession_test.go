package sessionmanager

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// moves records every chat hand-over as "from>to".
func moves(st *fakeStore) (transferStore, *[]string) {
	var got []string
	return transferStore{fakeStore: st, transfer: func(from, to domain.SessionID) {
		got = append(got, string(from)+">"+string(to))
	}}, &got
}

func TestTerminalReplacementTakesOverChatOnlyOnceStarted(t *testing.T) {
	for _, fail := range []bool{true, false} {
		m, st, _, ws := newManager()
		store, got := moves(st)
		m.store = store
		if fail {
			ws.createErr = errors.New("no worktree")
		}
		session, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{
			ProjectID: "mer", Kind: domain.KindOrchestrator, RequestedMode: domain.SessionModeTUI, ReplacesSessionID: "mer-retired",
		})
		if fail {
			if err == nil || len(*got) != 0 {
				t.Fatalf("failed start: err=%v moves=%v, want the chat left alone", err, *got)
			}
			continue
		}
		if err != nil || !slices.Equal(*got, []string{"mer-retired>" + string(session.ID)}) {
			t.Fatalf("started: err=%v moves=%v", err, *got)
		}
	}
}

func TestChatReplacementReturnsChatWhenPromptCannotBeQueued(t *testing.T) {
	launcher := &recordingLauncher{queueErr: errors.New("queue full")}
	m, st, _ := newChatManager(launcher)
	store, got := moves(st)
	m.store = store

	_, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{
		ProjectID: chatTestProject, Kind: domain.KindOrchestrator, RequestedMode: domain.SessionModeChat,
		ReplacesSessionID: "mer-retired", Async: true, Prompt: "go",
	})
	if err == nil || len(*got) != 2 || (*got)[0][:len("mer-retired>")] != "mer-retired>" || (*got)[1][len((*got)[1])-len(">mer-retired"):] != ">mer-retired" {
		t.Fatalf("err=%v moves=%v, want the chat moved and returned", err, *got)
	}
}

// A queued worker already being started still names the replaced orchestrator.
func TestSpawnNamingAReplacedOrchestratorJoinsItsSuccessor(t *testing.T) {
	m, st, _, _ := newManager()
	st.sessions["mer-retired"] = domain.SessionRecord{ID: "mer-retired", ProjectID: "mer", Kind: domain.KindOrchestrator, IsTerminated: true}
	successor, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{
		ProjectID: "mer", Kind: domain.KindOrchestrator, RequestedMode: domain.SessionModeTUI, ReplacesSessionID: "mer-retired",
	})
	if err != nil {
		t.Fatal(err)
	}
	worker, _, _, err := m.Spawn(context.Background(), ports.SpawnConfig{
		ProjectID: "mer", Kind: domain.KindWorker, RequestedMode: domain.SessionModeTUI, ParentSessionID: "mer-retired", Prompt: "do it",
	})
	if err != nil || worker.OrchestratorSessionID != successor.ID {
		t.Fatalf("worker owner = %q err=%v, want %s", worker.OrchestratorSessionID, err, successor.ID)
	}
}

func TestAdoptRetiredOrchestratorChat(t *testing.T) {
	old, newer := time.Unix(100, 0), time.Unix(200, 0)
	for name, tc := range map[string]struct {
		others []domain.SessionRecord
		want   []string
	}{
		"newest retired": {
			others: []domain.SessionRecord{
				{ID: "mer-1", IsTerminated: true, CreatedAt: old},
				{ID: "mer-2", IsTerminated: true, CreatedAt: newer},
			},
			want: []string{"mer-2>mer-9"},
		},
		"another one live": {others: []domain.SessionRecord{{ID: "mer-1", IsTerminated: true}, {ID: "mer-2"}}},
		"moved away":       {others: []domain.SessionRecord{{ID: "mer-1", IsTerminated: true, MovedTo: &domain.SessionMove{}}}},
		"first ever":       {},
	} {
		t.Run(name, func(t *testing.T) {
			m, st, _, _ := newManager()
			for _, rec := range tc.others {
				rec.ProjectID, rec.Kind = "mer", domain.KindOrchestrator
				st.sessions[rec.ID] = rec
			}
			rec := domain.SessionRecord{ID: "mer-9", ProjectID: "mer", Kind: domain.KindOrchestrator}
			st.sessions[rec.ID] = rec
			store, got := moves(st)
			m.store = store

			m.adoptRetiredOrchestratorChat(context.Background(), rec)

			if !slices.Equal(*got, tc.want) {
				t.Fatalf("moves = %v, want %v", *got, tc.want)
			}
		})
	}
}
