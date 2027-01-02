package store

import (
	"context"
	"database/sql"
	"errors"
)

// OfflineTraining is the durable record for one offline-training session.
// Snapshot is an immutable JSON snapshot captured when training starts.
type OfflineTraining struct {
	CharacterID int64
	SessionID   string
	StartedAt   int64
	Snapshot    string
	Status      string
	SettledAt   int64
}

func validateOfflineTraining(t OfflineTraining) error {
	if t.CharacterID <= 0 || t.SessionID == "" || t.StartedAt <= 0 || t.Snapshot == "" {
		return errors.New("invalid offline training record")
	}
	return nil
}

func (s *sqliteStore) StartOfflineTraining(ctx context.Context, t OfflineTraining) error {
	if err := validateOfflineTraining(t); err != nil { return err }
	res, err := s.db.ExecContext(ctx, `INSERT INTO offline_training(char_id,session_id,started_at,snapshot,status,settled_at)
		VALUES(?,?,?,?,'active',0)
		ON CONFLICT(char_id) DO UPDATE SET session_id=excluded.session_id,started_at=excluded.started_at,
		snapshot=excluded.snapshot,status='active',settled_at=0
		WHERE offline_training.status IN ('settled','cancelled')`,
		t.CharacterID,t.SessionID,t.StartedAt,t.Snapshot)
	if err != nil { return err }
	n, err := res.RowsAffected(); if err != nil { return err }; if n == 0 { return ErrExists }; return nil
}

func (s *postgresStore) StartOfflineTraining(ctx context.Context, t OfflineTraining) error {
	if err := validateOfflineTraining(t); err != nil { return err }
	res, err := s.db.ExecContext(ctx, `INSERT INTO offline_training(char_id,session_id,started_at,snapshot,status,settled_at)
		VALUES(?,?,?,?,'active',0)
		ON CONFLICT(char_id) DO UPDATE SET session_id=excluded.session_id,started_at=excluded.started_at,
		snapshot=excluded.snapshot,status='active',settled_at=0
		WHERE offline_training.status IN ('settled','cancelled')`,
		t.CharacterID,t.SessionID,t.StartedAt,t.Snapshot)
	if err != nil { return err }
	n, err := res.RowsAffected(); if err != nil { return err }; if n == 0 { return ErrExists }; return nil
}

func (s *sqliteStore) GetOfflineTraining(ctx context.Context, charID int64) (OfflineTraining, error) {
	var t OfflineTraining
	err := s.db.QueryRowContext(ctx, `SELECT char_id,session_id,started_at,snapshot,status,settled_at FROM offline_training WHERE char_id=?`,charID).
		Scan(&t.CharacterID,&t.SessionID,&t.StartedAt,&t.Snapshot,&t.Status,&t.SettledAt)
	if errors.Is(err,sql.ErrNoRows) { return OfflineTraining{},ErrNotFound }; return t,err
}

func (s *postgresStore) GetOfflineTraining(ctx context.Context, charID int64) (OfflineTraining, error) {
	var t OfflineTraining
	err := s.db.QueryRowContext(ctx, `SELECT char_id,session_id,started_at,snapshot,status,settled_at FROM offline_training WHERE char_id=?`,charID).
		Scan(&t.CharacterID,&t.SessionID,&t.StartedAt,&t.Snapshot,&t.Status,&t.SettledAt)
	if errors.Is(err,sql.ErrNoRows) { return OfflineTraining{},ErrNotFound }; return t,err
}

// SettleOfflineTraining commits the character progress and marks the session settled
// in one database transaction. A repeated or stale session ID cannot grant rewards twice.
func (s *sqliteStore) SettleOfflineTraining(ctx context.Context, c Character, sessionID string, settledAt int64) error {
	tx,err:=s.db.BeginTx(ctx,nil); if err!=nil{return err}; defer tx.Rollback()
	res,err:=tx.ExecContext(ctx,`UPDATE offline_training SET status='settling' WHERE char_id=? AND session_id=? AND status='active'`,c.ID,sessionID)
	if err!=nil{return err}; n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return ErrNotFound}
	if _,err=tx.ExecContext(ctx,progressSQL,progressArgs(c)...);err!=nil{return err}
	res,err=tx.ExecContext(ctx,`UPDATE offline_training SET status='settled',settled_at=? WHERE char_id=? AND session_id=? AND status='settling'`,settledAt,c.ID,sessionID)
	if err!=nil{return err};n,err=res.RowsAffected();if err!=nil{return err};if n==0{return ErrNotFound}
	return tx.Commit()
}

func (s *postgresStore) SettleOfflineTraining(ctx context.Context, c Character, sessionID string, settledAt int64) error {
	tx,err:=s.db.BeginTx(ctx,nil); if err!=nil{return err}; defer tx.Rollback()
	res,err:=tx.ExecContext(ctx,`UPDATE offline_training SET status='settling' WHERE char_id=? AND session_id=? AND status='active'`,c.ID,sessionID)
	if err!=nil{return err}; n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return ErrNotFound}
	if _,err=tx.ExecContext(ctx,progressSQL,progressArgs(c)...);err!=nil{return err}
	res,err=tx.ExecContext(ctx,`UPDATE offline_training SET status='settled',settled_at=? WHERE char_id=? AND session_id=? AND status='settling'`,settledAt,c.ID,sessionID)
	if err!=nil{return err};n,err=res.RowsAffected();if err!=nil{return err};if n==0{return ErrNotFound}
	return tx.Commit()
}
