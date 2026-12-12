package usage

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/toolevents"
)

// OpenCode 2 keeps one row per model response in session_message (type
// "assistant"), with the response's tokens, model and tool calls in its data.
// The row is rewritten in place while the response is produced, so the reader
// orders rows by their last update and reads a row again each time it changes;
// everything it feeds is idempotent: tool calls are keyed by OpenCode's call id,
// and usage is read only from a response that is complete.

// openCodeV2Row is one assistant row as the reader hands it to the parser.
type openCodeV2Row struct {
	MessageID string `json:"message_id"`
	SessionID string `json:"session_id"`
	// Child is true for a row of a subagent's session.
	Child bool `json:"child"`
	// Directory is the workspace the row's session ran in.
	Directory string          `json:"directory"`
	Message   json.RawMessage `json:"message"`
}

func readOpenCodeV2Messages(ctx context.Context, db *sql.DB, nativeSessionID string, after int64, limit int) ([]jsonlRecord, error) {
	rows, err := db.QueryContext(ctx, `
WITH RECURSIVE tree(id) AS (
    SELECT id FROM session_v2 WHERE id = ? AND parent_id IS NULL
    UNION
    SELECT s.id FROM session_v2 s JOIN tree ON s.parent_id = tree.id
),
messages AS (
    SELECT m.id AS message_id, m.session_id, m.data, COALESCE(s.directory, '') AS directory,
           (m.time_updated << ?) | (m.rowid & ?) AS message_cursor
    FROM session_message m
    JOIN session_v2 s ON s.id = m.session_id
    WHERE m.session_id IN (SELECT id FROM tree) AND m.type = 'assistant'
      AND m.time_updated > 0 AND m.time_updated >= ?
)
SELECT message_cursor, message_id, session_id, data, directory
FROM messages
WHERE message_cursor > ?
ORDER BY message_cursor
LIMIT ?`,
		nativeSessionID, openCodeCursorTieBits, int64(1)<<openCodeCursorTieBits-1,
		after>>openCodeCursorTieBits, after, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var records []jsonlRecord
	for rows.Next() {
		var cursor int64
		var row openCodeV2Row
		var data string
		if err := rows.Scan(&cursor, &row.MessageID, &row.SessionID, &data, &row.Directory); err != nil {
			return nil, err
		}
		if !json.Valid([]byte(data)) {
			// Keep the cursor moving past a row that is not JSON.
			data = "null"
		}
		row.Message = json.RawMessage(data)
		row.Child = row.SessionID != nativeSessionID
		encoded, err := json.Marshal(row)
		if err != nil {
			return nil, err
		}
		records = append(records, jsonlRecord{Data: encoded, Offset: cursor})
	}
	return records, rows.Err()
}

var openCodeV2ToolEvents = toolevents.OpenCode{For: domain.HarnessOpenCodeV2}

func parseOpenCodeV2(source domain.UsageSourceContext, records []jsonlRecord, result *parseResult) {
	eventsByKey := make(map[string]domain.ModelUsageEvent)
	for _, record := range records {
		var row openCodeV2Row
		if err := json.Unmarshal(record.Data, &row); err != nil || row.MessageID == "" {
			recordMalformed(result)
			continue
		}
		if string(row.Message) == "null" {
			recordMalformed(result)
			continue
		}
		parseOpenCodeV2ToolEvents(row, result)

		// Usage belongs to a response that has finished: until then its
		// tokens are not final.
		var message struct {
			Model struct {
				ID         string `json:"id"`
				ProviderID string `json:"providerID"`
			} `json:"model"`
			Time struct {
				Created   int64 `json:"created"`
				Completed int64 `json:"completed"`
			} `json:"time"`
		}
		var step openCodeStepFinishPart
		if json.Unmarshal(row.Message, &message) != nil || json.Unmarshal(row.Message, &step) != nil {
			recordMalformed(result)
			continue
		}
		if message.Time.Completed <= 0 || step.Tokens == nil {
			continue
		}
		step.Type = openCodeStepFinish
		// The usage record keeps the counters only, never the response's text.
		slim, err := json.Marshal(struct {
			Type   string   `json:"type"`
			Tokens any      `json:"tokens"`
			Cost   *float64 `json:"cost,omitempty"`
		}{openCodeStepFinish, step.Tokens, step.Cost})
		if err != nil {
			recordMalformed(result)
			continue
		}
		usageRow := openCodeStepRow{
			PartID: row.MessageID, SessionID: row.SessionID, MessageID: row.MessageID,
			ProviderID: message.Model.ProviderID, ModelID: message.Model.ID, Step: slim,
		}
		// A response's usage is the request that started it, so it sits at the
		// response's start: the tool calls it made come after it, and the next
		// response is the first to carry their results.
		addOpenCodeUsage(source, "opencode", openCodePricingVersion, usageRow, step, message.Time.Created, eventsByKey, result)
	}
}

// parseOpenCodeV2ToolEvents reads the tool calls of one assistant row. A call a
// subagent made lands in the subagent's own session, so every event of such a
// row is flagged.
func parseOpenCodeV2ToolEvents(row openCodeV2Row, result *parseResult) {
	envelope, err := json.Marshal(struct {
		ID   string          `json:"id"`
		Data json.RawMessage `json:"data"`
	}{row.MessageID, row.Message})
	if err != nil {
		return
	}
	events := openCodeV2ToolEvents.Extract(domain.ToolEventInput{
		Source: domain.ToolSourceTranscript, Event: toolevents.OpenCodeAssistantEvent, Payload: envelope, Cwd: row.Directory,
	})
	for i := range events {
		events[i].Subagent = row.Child
	}
	result.ToolEvents = append(result.ToolEvents, events...)
}
