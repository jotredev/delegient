package usage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	usagesvc "github.com/aoagents/agent-orchestrator/backend/internal/service/usage"
)

// piToolLines are records with the key names and shapes of the session files
// pi writes, with invented content.
var piToolLines = []string{
	`{"type":"session","version":3,"id":"pi-root","timestamp":"2026-10-01T10:00:00.000Z","cwd":"/repo"}`,
	`{"type":"message","id":"a1","timestamp":"2026-10-01T10:00:05.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_cmd","name":"bash","arguments":{"command":"go test ./..."}},{"type":"toolCall","id":"call_read","name":"read","arguments":{"path":"/repo/main.go"}}],"provider":"acme","model":"m","usage":{"input":10,"output":2,"cacheRead":0,"cacheWrite":0},"stopReason":"toolUse","timestamp":1790848802000}}`,
	`{"type":"message","id":"t1","timestamp":"2026-10-01T10:00:07.000Z","message":{"role":"toolResult","toolCallId":"call_cmd","toolName":"bash","content":[{"type":"text","text":"FAIL\n\nCommand exited with code 1"}],"isError":true,"timestamp":1790848807000}}`,
	`{"type":"message","id":"t2","timestamp":"2026-10-01T10:00:08.000Z","message":{"role":"toolResult","toolCallId":"call_read","toolName":"read","content":[{"type":"text","text":"file text"}],"isError":false,"timestamp":1790848808000}}`,
}

func TestIngestorRecordsPiToolCallsAcrossReads(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	now := time.Unix(1700000000, 0).UTC()
	store, session := seedUsageTestSession(t, dataDir, "usage", domain.HarnessPi, domain.ActivityIdle, "", now)
	binding, err := store.UpsertUsageBinding(ctx, domain.UsageBindingRecord{
		SessionID: session.ID, Harness: domain.HarnessPi, NativeRootID: "pi-root", State: domain.UsageBindingActive, UpdatedAt: now,
	})
	mustNoError(t, err)
	path := filepath.Join(t.TempDir(), "pi-session.jsonl")
	// The first read ends after the model's response: the calls are running.
	mustNoError(t, os.WriteFile(path, []byte(strings.Join(piToolLines[:2], "\n")+"\n"), 0o600))
	path = canonicalTranscriptPath(path)
	identity, err := usagesvc.SourceIdentity(ctx, path)
	mustNoError(t, err)
	source, err := store.InsertUsageSource(ctx, domain.UsageSourceRecord{
		BindingID: binding.ID, Kind: domain.UsageSourcePiSession, NativeSessionID: "pi-root",
		ArtifactPath: path, FileIdentity: identity, State: domain.UsageSourcePending, UpdatedAt: now,
	})
	mustNoError(t, err)
	ingestor := NewIngestor(store, IngestorConfig{Clock: func() time.Time { return now }, ToolCalls: store})
	ingestSourceFully(ctx, t, ingestor, source.ID)

	calls, err := store.ListToolCalls(ctx, session.ID, "", time.Time{}, 50)
	mustNoError(t, err)
	if len(calls) != 1 || calls[0].Command != "go test ./..." || calls[0].EndedAt != nil {
		t.Fatalf("running command = %+v", calls)
	}

	// The results arrive in a later read, and name no command and no path.
	appendFile(t, path, strings.Join(piToolLines[2:], "\n")+"\n")
	ingestSourceFully(ctx, t, ingestor, source.ID)

	calls, err = store.ListToolCalls(ctx, session.ID, "", time.Time{}, 50)
	mustNoError(t, err)
	if len(calls) != 1 {
		t.Fatalf("calls = %+v", calls)
	}
	cmd := calls[0]
	if cmd.Command != "go test ./..." || !cmd.Failed || cmd.ExitCode == nil || *cmd.ExitCode != 1 ||
		cmd.EndedAt == nil ||
		cmd.StartedAt.UnixMilli() != time.Date(2026, 10, 1, 10, 0, 5, 0, time.UTC).UnixMilli() ||
		cmd.EndedAt.UnixMilli() != 1790848807000 {
		t.Fatalf("command = %+v", cmd)
	}
	files, err := store.ListFileToolCalls(ctx, session.ID, time.Time{}, 50)
	mustNoError(t, err)
	if len(files) != 1 || files[0].Kind != domain.ToolCallRead || files[0].FilePath != "main.go" || files[0].EndedAt == nil || files[0].Failed {
		t.Fatalf("file calls = %+v", files)
	}
}

func TestPiFamilyDialectsRecordNoToolCallsUntilVerified(t *testing.T) {
	for _, kind := range []domain.UsageSourceKind{domain.UsageSourceOMPSession, domain.UsageSourcePrimeAgentSession, domain.UsageSourceKimchiSession} {
		records := make([]jsonlRecord, 0, len(piToolLines))
		for _, l := range piToolLines {
			records = append(records, jsonlRecord{Data: []byte(l)})
		}
		result := parseRecords(usageSource(kind), records, 10, time.Unix(1700000000, 0).UTC())
		if len(result.ToolEvents) != 0 {
			t.Errorf("%s recorded tool calls from an unverified adapter: %+v", kind, result.ToolEvents)
		}
	}
	result := parseRecords(usageSource(domain.UsageSourcePiSession), []jsonlRecord{{Data: []byte(piToolLines[1])}}, 10, time.Unix(1700000000, 0).UTC())
	if len(result.ToolEvents) != 2 {
		t.Fatalf("pi events = %+v", result.ToolEvents)
	}
}
