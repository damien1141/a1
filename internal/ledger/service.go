package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"
)

// Service persists the memory ledger for a session. Ported from Crush's
// ledger.Service: the same five operations, over a1's sqlite vault DB.
type Service interface {
	// Decay records what a bounded render could not keep, as retirement rows
	// tagged with checkpointID so undoing that checkpoint can revert them.
	// It returns how many entries were retired.
	Decay(ctx context.Context, sessionID, checkpointID string, budget RenderBudget) (int, error)
	// UndoDecay removes the decay retirement recorded for checkpointID,
	// making the entries it retired active again. Returns how many were
	// restored.
	UndoDecay(ctx context.Context, sessionID, checkpointID string) (int, error)
	// Append records entries and returns the rows actually stored, in
	// insertion order. Seq numbers are assigned here rather than by callers,
	// so the ledger's only clock cannot fork under concurrent observers.
	Append(ctx context.Context, sessionID string, entries []Entry) ([]Entry, error)
	// Ledger returns the stored entries and the watermark they were taken
	// through, as the render consumes them.
	Ledger(ctx context.Context, sessionID string) (Ledger, error)
	// Count returns how many entries a session holds, including retired
	// ones.
	Count(ctx context.Context, sessionID string) (int, error)
}

type service struct {
	db    *sql.DB
	mu    sync.Mutex
	locks map[string]*sync.Mutex
	once  sync.Once
}

// NewService builds a ledger service over the shared query layer.
func NewService(db *sql.DB) Service {
	return &service{db: db, locks: make(map[string]*sync.Mutex)}
}

func (s *service) init(ctx context.Context) error {
	var err error
	s.once.Do(func() {
		_, err = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS memory_ledger (
			session_id TEXT NOT NULL,
			seq INTEGER NOT NULL,
			id TEXT NOT NULL,
			kind TEXT NOT NULL,
			text TEXT NOT NULL,
			relevance INTEGER NOT NULL,
			sources TEXT NOT NULL DEFAULT '[]',
			retires TEXT NOT NULL DEFAULT '[]',
			retired_checkpoint TEXT,
			PRIMARY KEY (session_id, seq)
		)`)
	})
	return err
}

func (s *service) lockSession(sessionID string) func() {
	s.mu.Lock()
	mu, ok := s.locks[sessionID]
	if !ok {
		mu = &sync.Mutex{}
		s.locks[sessionID] = mu
	}
	s.mu.Unlock()
	mu.Lock()
	return mu.Unlock
}

func encodeJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeStringList(s string) []string {
	var out []string
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

func decodeIntList(s string) []int {
	var out []int
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

func rowToEntry(sessionID string, seq int, id, kind, text string, relevance int, sources, retires, retired string) Entry {
	return Entry{
		Seq:       seq,
		ID:        id,
		Kind:      EntryKind(kind),
		Text:      text,
		Relevance: Relevance(relevance),
		Sources:   decodeStringList(sources),
		Retires:   decodeIntList(retires),
	}
}

func (s *service) Append(ctx context.Context, sessionID string, entries []Entry) ([]Entry, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	unlock := s.lockSession(sessionID)
	defer unlock()

	var maxSeq int
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) FROM memory_ledger WHERE session_id = ?`, sessionID).Scan(&maxSeq)
	if err != nil {
		return nil, fmt.Errorf("ledger: seq lookup: %w", err)
	}

	stored := make([]Entry, 0, len(entries))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for i, e := range entries {
		maxSeq++
		e.Seq = maxSeq
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO memory_ledger (session_id, seq, id, kind, text, relevance, sources, retires)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			sessionID, e.Seq, e.ID, string(e.Kind), e.Text, int(e.Relevance),
			encodeJSON(e.Sources), encodeJSON(e.Retires),
		); err != nil {
			return nil, fmt.Errorf("ledger: insert entry %d: %w", i, err)
		}
		stored = append(stored, e)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return stored, nil
}

func (s *service) Ledger(ctx context.Context, sessionID string) (Ledger, error) {
	if err := s.init(ctx); err != nil {
		return Ledger{}, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT seq, id, kind, text, relevance, sources, retires FROM memory_ledger
		 WHERE session_id = ? AND retired_checkpoint IS NULL ORDER BY seq`, sessionID)
	if err != nil {
		return Ledger{}, err
	}
	defer rows.Close()
	var out Ledger
	maxSeq := 0
	for rows.Next() {
		var seq int
		var id, kind, text, sources, retires string
		var relevance int
		if err := rows.Scan(&seq, &id, &kind, &text, &relevance, &sources, &retires); err != nil {
			return Ledger{}, err
		}
		out.Entries = append(out.Entries, rowToEntry(sessionID, seq, id, kind, text, relevance, sources, retires, ""))
		if seq > maxSeq {
			maxSeq = seq
		}
	}
	if err := rows.Err(); err != nil {
		return Ledger{}, err
	}
	// Divergence (documented): Crush tracks the transcript watermark from
	// observer progress; a1's v1 derives CoversThrough from the stored seq
	// span. The observer integration (follow-up) sets it from real
	// transcript progress.
	out.CoversThrough = maxSeq
	return out, nil
}

func (s *service) Count(ctx context.Context, sessionID string) (int, error) {
	if err := s.init(ctx); err != nil {
		return 0, err
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM memory_ledger WHERE session_id = ?`, sessionID).Scan(&n)
	return n, err
}

func (s *service) Decay(ctx context.Context, sessionID, checkpointID string, budget RenderBudget) (int, error) {
	if err := s.init(ctx); err != nil {
		return 0, err
	}
	unlock := s.lockSession(sessionID)
	defer unlock()

	led, err := s.Ledger(ctx, sessionID)
	if err != nil {
		return 0, err
	}
	_, dropped := led.Select(budget)
	if len(dropped) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, e := range dropped {
		if _, err := tx.ExecContext(ctx,
			`UPDATE memory_ledger SET retired_checkpoint = ? WHERE session_id = ? AND seq = ?`,
			checkpointID, sessionID, e.Seq); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(dropped), nil
}

func (s *service) UndoDecay(ctx context.Context, sessionID, checkpointID string) (int, error) {
	if err := s.init(ctx); err != nil {
		return 0, err
	}
	unlock := s.lockSession(sessionID)
	defer unlock()

	res, err := s.db.ExecContext(ctx,
		`UPDATE memory_ledger SET retired_checkpoint = NULL WHERE session_id = ? AND retired_checkpoint = ?`,
		sessionID, checkpointID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
