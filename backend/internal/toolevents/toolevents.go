// Package toolevents is the seam between each agent harness's own tool-call
// format and the one ToolEvent contract (domain.ToolEvent): every harness gets
// an adapter that turns its raw hook payload, transcript record or chat event
// into ToolEvents, the same idea as an AI SDK normalizing each provider into one
// response shape. Past the adapter nothing knows which harness produced an event.
package toolevents

import (
	"sync"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// Registry maps a harness to its adapter.
//
// A harness can have two adapters: one for its terminal source (hook or
// transcript) and one for its chat driver. They read different payloads, so they
// are kept apart and the input's Source picks one.
type Registry struct {
	mu       sync.RWMutex
	adapters map[domain.AgentHarness]domain.ToolEventAdapter
	chat     map[domain.AgentHarness]domain.ToolEventAdapter
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{adapters: map[domain.AgentHarness]domain.ToolEventAdapter{}, chat: map[domain.AgentHarness]domain.ToolEventAdapter{}}
}

// Register adds an adapter under its harness, replacing an earlier one.
func (r *Registry) Register(a domain.ToolEventAdapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[a.Harness()] = a
}

// RegisterChat adds a harness's chat adapter, replacing an earlier one.
func (r *Registry) RegisterChat(a domain.ToolEventAdapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chat[a.Harness()] = a
}

// LookupChat returns the harness's chat adapter when one is registered and
// verified.
func (r *Registry) LookupChat(h domain.AgentHarness) (domain.ToolEventAdapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.chat[h]
	if !ok || a == nil || !a.Verified() {
		return nil, false
	}
	return a, true
}

// Lookup returns the harness's adapter when one is registered and verified. A
// harness with no usable adapter records no tool calls.
func (r *Registry) Lookup(h domain.AgentHarness) (domain.ToolEventAdapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[h]
	if !ok || a == nil || !a.Verified() {
		return nil, false
	}
	return a, true
}

// ChatHarnesses are the harnesses that have a chat driver (ACP, the Codex
// app-server or the Unreal agent). One chat adapter serves them all.
var ChatHarnesses = []domain.AgentHarness{
	domain.HarnessCodex, domain.HarnessClaudeCode, domain.HarnessOpenCode, domain.HarnessOpenCodeV2, domain.HarnessDroid,
	domain.HarnessGrok, domain.HarnessKimi, domain.HarnessKimchi, domain.HarnessPi, domain.HarnessCursor, domain.HarnessOMP,
	domain.HarnessQwen, domain.HarnessUnreal, domain.HarnessDeepSeek, domain.HarnessCommandCode, domain.HarnessCopilot,
	domain.HarnessAgy, domain.HarnessDockerAgent, domain.HarnessHermes,
}

// Default is the registry of the adapters that ship: Claude Code (hooks), Codex
// (rollout), OpenCode 2 (session_message rows), Antigravity (conversation
// steps) and pi (session JSONL), plus the chat adapter of every harness with a chat driver. Every other
// harness records nothing until its adapter is written against payloads captured
// from the real harness.
func Default() *Registry {
	r := NewRegistry()
	r.Register(ClaudeCode{})
	r.Register(Codex{})
	r.Register(OpenCode{For: domain.HarnessOpenCodeV2})
	r.Register(Agy{})
	r.Register(Pi{For: domain.HarnessPi})
	// The adapters below are written and tested against invented fixtures that
	// follow each harness's documented or partly observed format, but no real
	// sample of the harness's own tool data was available. They are registered
	// unverified: ready, and recording nothing until verified.
	r.Register(Cursor{})
	r.Register(Gemini{})
	r.Register(Copilot{})
	r.Register(OpenCodeV1{For: domain.HarnessOpenCode})
	r.Register(OpenCodeV1{For: domain.HarnessKilocode})
	r.Register(Pi{For: domain.HarnessOMP})
	r.Register(Pi{For: domain.HarnessPrimeAgent})
	for _, h := range ChatHarnesses {
		r.RegisterChat(Chat{For: h})
	}
	return r
}

// Extract runs the harness's adapter on in. It returns nothing for a harness
// with no registered, verified adapter.
func (r *Registry) Extract(h domain.AgentHarness, in domain.ToolEventInput) []domain.ToolEvent {
	lookup := r.Lookup
	if in.Source == domain.ToolSourceChat {
		lookup = r.LookupChat
	}
	a, ok := lookup(h)
	if !ok {
		return nil
	}
	return a.Extract(in)
}
