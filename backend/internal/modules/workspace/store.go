package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"
)

type Store struct {
	app    *sqlx.DB
	reader *sqlx.DB
}

func NewStore(app, reader *sqlx.DB) *Store {
	return &Store{app: app, reader: reader}
}

func (s *Store) ListConversations(ctx context.Context, tenant, account string) ([]Conversation, error) {
	rows := []Conversation{}
	err := s.app.SelectContext(ctx, &rows, "SELECT id,title,active_run,updated_at FROM conversations WHERE tenant_id=? AND account_id=? ORDER BY updated_at DESC LIMIT 100", tenant, account)
	return rows, err
}

func (s *Store) CreateConversation(ctx context.Context, id, tenant, account string) error {
	_, err := s.app.ExecContext(ctx, "INSERT INTO conversations(id,tenant_id,account_id,title) VALUES(?,?,?,'新会话')", id, tenant, account)
	return err
}

func (s *Store) RenameConversation(ctx context.Context, tenant, account, id, title string) (int64, error) {
	res, err := s.app.ExecContext(ctx, "UPDATE conversations SET title=? WHERE tenant_id=? AND account_id=? AND id=?", title, tenant, account, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ListPreferences(ctx context.Context, tenant, account string) ([]Preference, error) {
	rows := []Preference{}
	err := s.app.SelectContext(ctx, &rows, "SELECT dataset_id,name,value FROM preferences WHERE tenant_id=? AND account_id=? ORDER BY updated_at DESC", tenant, account)
	return rows, err
}

func (s *Store) DimensionValueExists(ctx context.Context, batchID, name, value string, stores []string) (bool, error) {
	q := "SELECT 1 FROM retail_lines WHERE batch_id=? AND " + name + "=?"
	args := []any{batchID, value}
	if len(stores) > 0 {
		q += " AND store IN (?)"
		args = append(args, stores)
	}
	q, args, err := sqlx.In(q+" LIMIT 1", args...)
	if err != nil {
		return false, err
	}
	var found int
	err = s.reader.GetContext(ctx, &found, q, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) UpsertPreference(ctx context.Context, tenant, account, datasetID, name, value string) error {
	_, err := s.app.ExecContext(ctx, "INSERT INTO preferences(tenant_id,account_id,dataset_id,name,value) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE value=?,updated_at=NOW(6)", tenant, account, datasetID, name, value, value)
	return err
}

func (s *Store) DeletePreference(ctx context.Context, tenant, account, datasetID, name string) error {
	_, err := s.app.ExecContext(ctx, "DELETE FROM preferences WHERE tenant_id=? AND account_id=? AND dataset_id=? AND name=?", tenant, account, datasetID, name)
	return err
}

func (s *Store) UpsertFeedback(ctx context.Context, runID string, fb Feedback) error {
	_, err := s.app.ExecContext(ctx, "INSERT INTO feedback VALUES(?,?,?) ON DUPLICATE KEY UPDATE rating=?,reason=?", runID, fb.Rating, fb.Reason, fb.Rating, fb.Reason)
	return err
}

func (s *Store) FindFeedback(ctx context.Context, runID string) (Feedback, bool, error) {
	var fb Feedback
	err := s.app.GetContext(ctx, &fb, "SELECT rating,reason FROM feedback WHERE run_id=?", runID)
	if errors.Is(err, sql.ErrNoRows) {
		return Feedback{}, false, nil
	}
	return fb, err == nil, err
}

func (s *Store) ListEvaluations(ctx context.Context, tenant string) ([]json.RawMessage, error) {
	rows := []json.RawMessage{}
	err := s.app.SelectContext(ctx, &rows, "SELECT JSON_OBJECT('id',id,'name',name,'dataset_id',dataset_id,'batch_id',batch_id,'status',status,'report',report,'error',error,'created_at',created_at,'finished_at',finished_at) FROM evaluations WHERE tenant_id=? ORDER BY created_at DESC LIMIT 30", tenant)
	return rows, err
}

func (s *Store) InsertEvaluation(ctx context.Context, id, tenant, account, datasetID, batchID, name string, cases []byte) error {
	_, err := s.app.ExecContext(ctx, "INSERT INTO evaluations(id,tenant_id,account_id,dataset_id,batch_id,name,cases,status) VALUES(?,?,?,?,?,?,?,'queued')", id, tenant, account, datasetID, batchID, name, cases)
	return err
}

func (s *Store) MarkEvaluationFailed(ctx context.Context, id, errMsg string) error {
	_, err := s.app.ExecContext(ctx, "UPDATE evaluations SET status='failed',error=? WHERE id=?", errMsg, id)
	return err
}
