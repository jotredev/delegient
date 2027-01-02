package sessionmanager

import (
	"context"
	"errors"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	browsersvc "github.com/aoagents/agent-orchestrator/backend/internal/service/browser"
)

type probedRuntime struct {
	*fakeRuntime
	alive bool
	err   error
}

func (r probedRuntime) IsAlive(context.Context, ports.RuntimeHandle) (bool, error) {
	return r.alive, r.err
}

func TestAgentRunningAsksTheControllerOrTheRuntime(t *testing.T) {
	busy := errors.New("runtime did not answer")
	for name, tc := range map[string]struct {
		mode       domain.SessionMode
		controller bool
		runtime    probedRuntime
		terminated bool
		want       bool
		wantErr    error
	}{
		"chat with a controller":    {mode: domain.SessionModeChat, controller: true, want: true},
		"chat without one":          {mode: domain.SessionModeChat},
		"terminal alive":            {mode: domain.SessionModeTUI, runtime: probedRuntime{alive: true}, want: true},
		"terminal gone":             {mode: domain.SessionModeTUI},
		"runtime server gone":       {mode: domain.SessionModeTUI, runtime: probedRuntime{err: ports.ErrRuntimeUnavailable}},
		"terminal cannot be probed": {mode: domain.SessionModeTUI, runtime: probedRuntime{err: busy}, wantErr: busy},
		"terminated":                {mode: domain.SessionModeChat, controller: true, terminated: true},
	} {
		t.Run(name, func(t *testing.T) {
			st := newFakeStore()
			rec := mkLive("mer-1")
			rec.Mode, rec.IsTerminated = tc.mode, tc.terminated
			rec.Metadata.RuntimeHandleID = "pane-1"
			st.sessions[rec.ID] = rec
			tc.runtime.fakeRuntime = &fakeRuntime{}
			m := New(Deps{Runtime: tc.runtime, Store: st, Chat: &recordingLauncher{live: tc.controller}})
			got, err := m.AgentRunning(context.Background(), rec.ID)
			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Fatalf("running = %v, %v; want %v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// A conditional close that refuses leaves the session as it was.
func TestKillIfIdleClosesNothingItCannotCallIdle(t *testing.T) {
	ctx := context.Background()
	busy := errors.New("runtime did not answer")
	for name, tc := range map[string]struct {
		runtime probedRuntime
		want    error
	}{
		"agent running":  {runtime: probedRuntime{alive: true}, want: ErrAgentRunning},
		"cannot be told": {runtime: probedRuntime{err: busy}, want: ErrAgentStateUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			st := newFakeStore()
			rec := mkLive("mer-1")
			rec.Mode, rec.Metadata.RuntimeHandleID = domain.SessionModeTUI, "pane-1"
			st.sessions[rec.ID] = rec
			tc.runtime.fakeRuntime = &fakeRuntime{}
			m := New(Deps{Runtime: tc.runtime, Store: st, Agents: fakeAgents{}, Workspace: &fakeWorkspace{}, Lifecycle: &fakeLCM{store: st}})
			if _, err := m.KillIfIdle(ctx, rec.ID); !errors.Is(err, tc.want) {
				t.Fatalf("close = %v, want %v", err, tc.want)
			}
			if st.sessions[rec.ID].IsTerminated || tc.runtime.destroyed != 0 {
				t.Fatalf("closed: terminated %v, destroyed %d", st.sessions[rec.ID].IsTerminated, tc.runtime.destroyed)
			}
		})
	}
	t.Run("start under way", func(t *testing.T) {
		launcher := &recordingLauncher{}
		m, st, _ := newChatManager(launcher)
		m.browserCapabilities = browsersvc.NewAuthority()
		deferred := deferredBackground(m)
		rec, _, _, err := m.Spawn(ctx, asyncChatSpawnConfig("do the thing"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.KillIfIdle(ctx, rec.ID); !errors.Is(err, ErrAgentRunning) {
			t.Fatalf("close during the start = %v", err)
		}
		(*deferred)[0]()
		if st.sessions[rec.ID].IsTerminated || len(launcher.started) != 1 {
			t.Fatalf("terminated %v, started %d; want the start to finish", st.sessions[rec.ID].IsTerminated, len(launcher.started))
		}
	})
}
