package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/storage/sqlite/gen"
)

// An orchestrator's chat is one project-scoped conversation that a clean
// replacement hands to its successor. The turns of the replaced orchestrators
// stay in it, so their records can only be deleted together with it.

// OrchestratorPredecessors are the retired orchestrators whose chat id
// continues, however many replacements ago. One that is running again, or that
// talked in a chat of its own since, is an orchestrator in its own right and is
// left out.
func (s *Store) OrchestratorPredecessors(ctx context.Context, id domain.SessionID) ([]domain.SessionID, error) {
	rows, err := s.readDB.QueryContext(ctx, `
WITH owned AS (
    SELECT id FROM conversations WHERE scope = 'project' AND current_session_id = ?1
), traced (session_id) AS (
    SELECT handled_by_session_id FROM conversation_turns WHERE conversation_id IN (SELECT id FROM owned)
    UNION SELECT session_id FROM conversation_provider_events WHERE conversation_id IN (SELECT id FROM owned)
    UNION SELECT session_id FROM conversation_branches WHERE conversation_id IN (SELECT id FROM owned)
    UNION SELECT predecessor_session_id FROM orchestrator_predecessors WHERE successor_session_id = ?1
)
SELECT p.id FROM sessions p JOIN sessions o ON o.id = ?1
WHERE p.id IN (SELECT session_id FROM traced) AND p.id <> o.id AND p.project_id = o.project_id
  AND p.kind = 'orchestrator' AND p.is_terminated = 1
  AND NOT EXISTS (
    SELECT 1 FROM conversations c
    WHERE c.scope = 'project' AND c.current_session_id = p.id
      AND (c.latest_sequence > 0 OR EXISTS (SELECT 1 FROM conversation_turns t WHERE t.conversation_id = c.id))
  )
ORDER BY p.num`, id)
	if err != nil {
		return nil, fmt.Errorf("list predecessors of %s: %w", id, err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.SessionID
	for rows.Next() {
		var predecessor domain.SessionID
		if err := rows.Scan(&predecessor); err != nil {
			return nil, fmt.Errorf("list predecessors of %s: %w", id, err)
		}
		out = append(out, predecessor)
	}
	return out, rows.Err()
}

// OrchestratorSuccessor is the orchestrator that now holds the chat id took
// part in before it was replaced, and whose deletion takes id with it. A
// replaced one that is running again, or has a chat of its own, has none.
func (s *Store) OrchestratorSuccessor(ctx context.Context, id domain.SessionID) (domain.SessionID, bool, error) {
	var successor domain.SessionID
	err := s.readDB.QueryRowContext(ctx, `
SELECT successor_session_id FROM orchestrator_predecessors WHERE predecessor_session_id = ?1
UNION ALL
SELECT c.current_session_id FROM conversations c
JOIN sessions p ON p.id = ?1 AND p.kind = 'orchestrator'
WHERE c.scope = 'project' AND c.project_id = p.project_id
  AND c.current_session_id IS NOT NULL AND c.current_session_id <> p.id
  AND (EXISTS (SELECT 1 FROM conversation_turns t WHERE t.conversation_id = c.id AND t.handled_by_session_id = p.id)
    OR EXISTS (SELECT 1 FROM conversation_branches b WHERE b.conversation_id = c.id AND b.session_id = p.id)
    OR EXISTS (SELECT 1 FROM conversation_provider_events e WHERE e.conversation_id = c.id AND e.session_id = p.id))
LIMIT 1`, id).Scan(&successor)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("find successor of %s: %w", id, err)
	}
	predecessors, err := s.OrchestratorPredecessors(ctx, successor)
	if err != nil || !slices.Contains(predecessors, id) {
		return "", false, err
	}
	return successor, true, nil
}

// SharedSessionHistory returns the first of ids whose deletion would still be
// refused with domain.ErrSessionHistoryShared once the chats of the
// orchestrators among them are gone.
func (s *Store) SharedSessionHistory(ctx context.Context, ids []domain.SessionID) (domain.SessionID, bool, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return "", false, err
	}
	var shared domain.SessionID
	err = s.readDB.QueryRowContext(ctx, `
WITH doomed (id) AS (SELECT value FROM json_each(?1)),
gone (id) AS (
    SELECT id FROM conversations WHERE session_id IN (SELECT id FROM doomed)
    UNION SELECT id FROM conversations WHERE scope = 'project' AND current_session_id IN (SELECT id FROM doomed)
    UNION SELECT c.id FROM conversations c JOIN review r ON r.id = c.review_id
        WHERE r.session_id IN (SELECT id FROM doomed)
)
SELECT handled_by_session_id FROM conversation_turns
WHERE handled_by_session_id IN (SELECT id FROM doomed) AND conversation_id NOT IN (SELECT id FROM gone)
    -- What a replaced orchestrator ran in a chat another one still holds is
    -- handed to that one (see DetachRestoredOrchestrator).
    AND NOT (handled_by_session_id IN (SELECT id FROM sessions WHERE kind = 'orchestrator')
        AND conversation_id IN (SELECT id FROM conversations
            WHERE scope = 'project' AND current_session_id NOT IN (SELECT id FROM doomed)))
UNION ALL
SELECT current_session_id FROM conversations
WHERE current_session_id IN (SELECT id FROM doomed) AND id NOT IN (SELECT id FROM gone)
LIMIT 1`, string(list)).Scan(&shared)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("check shared history: %w", err)
	}
	return shared, true, nil
}

// DeleteOrchestratorConversation deletes the chat of a stopped orchestrator and
// of those it replaced. It first records who they were, so that a repeated
// deletion still finds them once the chat that told is gone.
func (s *Store) DeleteOrchestratorConversation(ctx context.Context, id domain.SessionID, predecessors []domain.SessionID) error {
	family, err := json.Marshal(append([]domain.SessionID{id}, predecessors...))
	if err != nil {
		return err
	}
	if err := s.recordPredecessors(ctx, id, predecessors); err != nil {
		return fmt.Errorf("delete conversation of %s: %w", id, err)
	}
	const doomed = `SELECT c.id FROM conversations c JOIN sessions s ON s.id = c.current_session_id
WHERE c.scope = 'project' AND s.is_terminated = 1 AND c.current_session_id IN (SELECT value FROM json_each(?1))`
	// Long chats are emptied in batches, as deleting a session does.
	for _, table := range []string{"conversation_provider_events", "conversation_activities", "conversation_messages"} {
		query := `DELETE FROM ` + table + ` WHERE rowid IN (SELECT rowid FROM ` + table +
			` WHERE conversation_id IN (` + doomed + `) LIMIT ?2)`
		if err := s.drainSessionRows(ctx, query, domain.SessionID(family)); err != nil {
			return fmt.Errorf("delete conversation of %s: clear history: %w", id, err)
		}
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("delete conversation of %s: begin: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		// Retries and branches restrict deleting what they point at.
		`UPDATE conversation_branches SET parent_branch_id = NULL, fork_after_turn_id = NULL, replaced_turn_id = NULL
WHERE conversation_id IN (` + doomed + `)`,
		`UPDATE conversation_turns SET retry_of_turn_id = NULL
WHERE retry_of_turn_id IS NOT NULL AND conversation_id IN (` + doomed + `)`,
		`DELETE FROM conversations WHERE id IN (` + doomed + `)`,
	} {
		if _, err := tx.ExecContext(ctx, query, string(family)); err != nil {
			return fmt.Errorf("delete conversation of %s: %w", id, err)
		}
	}
	return tx.Commit()
}

// DetachRestoredOrchestrator cuts what ties an orchestrator that was replaced
// and brought back to the chat its successor holds, so that it can be deleted
// on its own, before and after it is stopped. What it ran there stays, filed
// under the successor: deleting its session would otherwise take those turns
// along. It changes nothing for any other orchestrator.
func (s *Store) DetachRestoredOrchestrator(ctx context.Context, id domain.SessionID) error {
	const others = `SELECT c.id FROM conversations c JOIN sessions p ON p.id = ?1 AND p.kind = 'orchestrator'
WHERE c.scope = 'project' AND c.project_id = p.project_id
  AND c.current_session_id IS NOT NULL AND c.current_session_id <> p.id`
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("detach %s: begin: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		`UPDATE conversation_turns SET handled_by_session_id =
    (SELECT current_session_id FROM conversations WHERE id = conversation_turns.conversation_id)
WHERE handled_by_session_id = ?1 AND conversation_id IN (` + others + `)`,
		`UPDATE conversation_branches SET session_id = NULL WHERE session_id = ?1 AND conversation_id IN (` + others + `)`,
		`UPDATE conversation_provider_events SET session_id = NULL WHERE session_id = ?1 AND conversation_id IN (` + others + `)`,
		`DELETE FROM orchestrator_predecessors WHERE predecessor_session_id = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return fmt.Errorf("detach %s: %w", id, err)
		}
	}
	return tx.Commit()
}

func (s *Store) recordPredecessors(ctx context.Context, successor domain.SessionID, predecessors []domain.SessionID) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for _, predecessor := range predecessors {
		if _, err := s.writeDB.ExecContext(ctx, upsertPredecessor, predecessor, successor); err != nil {
			return fmt.Errorf("record predecessor %s: %w", predecessor, err)
		}
	}
	return nil
}

const upsertPredecessor = `
INSERT INTO orchestrator_predecessors (predecessor_session_id, successor_session_id) VALUES (?1, ?2)
ON CONFLICT (predecessor_session_id) DO UPDATE SET successor_session_id = excluded.successor_session_id`

// linkPredecessor records that to took over from's chat, and with it whatever
// from had taken over.
func linkPredecessor(ctx context.Context, tx gen.DBTX, from, to domain.SessionID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM orchestrator_predecessors WHERE predecessor_session_id = ?`, to); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE orchestrator_predecessors SET successor_session_id = ? WHERE successor_session_id = ?`, to, from); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, upsertPredecessor, from, to)
	return err
}

// unlinkPredecessor undoes linkPredecessor for a successor that failed to start.
func unlinkPredecessor(ctx context.Context, tx gen.DBTX, predecessor, successor domain.SessionID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM orchestrator_predecessors WHERE predecessor_session_id = ? AND successor_session_id = ?`, predecessor, successor); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE orchestrator_predecessors SET successor_session_id = ? WHERE successor_session_id = ?`, predecessor, successor)
	return err
}
