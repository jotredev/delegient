package toolevents

import (
	"bytes"
	"sync"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

// CallPairs pairs the two records of a tool call across reads of one transcript
// file, for the harnesses whose transcript writes a call (what was asked: a
// command, a path) and its result (the outcome) as separate records. A result
// names neither the file a read or edit touched nor the working directory, so
// the call's own event is remembered by id, bounded and in memory only. A result
// whose call was not seen (the daemon started in the middle of the file, or
// restarted between the two records) is dropped for read and edit, where a row
// without a path would be meaningless, and kept for the rest.
type CallPairs struct {
	mu      sync.Mutex
	adapter domain.ToolEventAdapter
	event   string
	cwdOf   func(record []byte) (cwd string, header bool)
	cwd     string
	calls   map[string]domain.ToolEvent
	order   []string
}

const maxPendingCalls = 512

// NewCallPairs returns an empty pairing for one transcript file. event is the
// record type the adapter reads; cwdOf reports the working directory a header
// record states, and whether the record is that header.
func NewCallPairs(adapter domain.ToolEventAdapter, event string, cwdOf func(record []byte) (string, bool)) *CallPairs {
	return &CallPairs{adapter: adapter, event: event, cwdOf: cwdOf, calls: map[string]domain.ToolEvent{}}
}

// Events reads one JSONL record of the transcript.
func (c *CallPairs) Events(record []byte) []domain.ToolEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	record = bytes.TrimPrefix(record, []byte("\xef\xbb\xbf"))
	if cwd, header := c.cwdOf(record); header {
		if cwd != "" {
			c.cwd = cwd
		}
		return nil
	}
	input := domain.ToolEventInput{Source: domain.ToolSourceTranscript, Event: c.event, Payload: record, Cwd: c.cwd}
	events := c.adapter.Extract(input)
	out := events[:0]
	for _, ev := range events {
		switch {
		case ev.Status == domain.ToolStatusRunning:
			if _, seen := c.calls[ev.ID]; !seen {
				if len(c.order) >= maxPendingCalls {
					delete(c.calls, c.order[0])
					c.order = c.order[1:]
				}
				c.order = append(c.order, ev.ID)
			}
			c.calls[ev.ID] = ev
		case ev.Kind == "":
			// A result that does not name its tool: the adapter reads it again
			// knowing the call.
			call, ok := c.calls[ev.ID]
			if !ok {
				continue
			}
			input.Call = &call
			again := c.adapter.Extract(input)
			if len(again) != 1 || again[0].Kind == "" {
				continue
			}
			ev = again[0]
		}
		if (ev.Kind == domain.ToolCallRead || ev.Kind == domain.ToolCallEdit) && len(ev.FilePaths) == 0 && ev.Status != domain.ToolStatusRunning {
			call, ok := c.calls[ev.ID]
			if !ok {
				continue
			}
			ev.FilePaths = call.FilePaths
		}
		out = append(out, ev)
	}
	return out
}
