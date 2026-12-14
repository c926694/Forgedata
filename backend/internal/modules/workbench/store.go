package workbench

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

type Store struct {
	db *sqlx.DB
}

func NewStore(db *sqlx.DB) *Store {
	return &Store{db: db}
}

func (s *Store) DatasetExists(ctx context.Context, tenant, datasetID string) (bool, error) {
	var id string
	err := s.db.GetContext(ctx, &id, "SELECT id FROM datasets WHERE tenant_id=? AND id=?", tenant, datasetID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ListQueries(ctx context.Context, tenant, account, datasetID string) ([]SavedQuery, error) {
	args := []any{tenant, account}
	where := "name IS NOT NULL"
	if datasetID != "" {
		where = "name IS NULL AND dataset_id=?"
		args = append(args, datasetID)
	}
	var rows []SavedQuery
	err := s.db.SelectContext(ctx, &rows, "SELECT id,dataset_id,name,query_text,query_text AS statement,row_count,elapsed_ms,created_at FROM queries WHERE tenant_id=? AND account_id=? AND "+where+" ORDER BY created_at DESC LIMIT 100", args...)
	return rows, err
}

func (s *Store) InsertScript(ctx context.Context, id, tenant, account string, datasetID *string, name, sqlText string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO queries(id,tenant_id,account_id,dataset_id,name,query_text) VALUES(?,?,?,?,?,?)", id, tenant, account, datasetID, name, sqlText)
	return err
}

func (s *Store) InsertQueryHistory(ctx context.Context, id, tenant, account, datasetID, sqlText string, rowCount int, elapsedMS int64) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO queries(id,tenant_id,account_id,dataset_id,query_text,row_count,elapsed_ms) VALUES(?,?,?,?,?,?,?)", id, tenant, account, datasetID, sqlText, rowCount, elapsedMS)
	return err
}

func (s *Store) InsertCard(ctx context.Context, id, tenant, account, datasetID, board, title, chart string, shared bool, statements []byte, version int) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO cards(id,tenant_id,account_id,dataset_id,board,title,chart,shared,statements,version) VALUES(?,?,?,?,?,?,?,?,?,?)", id, tenant, account, datasetID, board, title, chart, shared, statements, version)
	return err
}

func (s *Store) InsertCampaignCard(ctx context.Context, id, tenant, account, board, title, campaignID string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO cards(id,tenant_id,account_id,board,title,chart,shared,statements,campaign,version) VALUES(?,?,?,?,?,'table',0,JSON_ARRAY(),?,1)", id, tenant, account, board, title, campaignID)
	return err
}

func (s *Store) ListVisibleCards(ctx context.Context, tenant, account, cardID string) ([]Card, error) {
	rows := []Card{}
	q := "SELECT * FROM cards WHERE tenant_id=? AND (account_id=? OR shared)"
	args := []any{tenant, account}
	if cardID != "" {
		q += " AND id=?"
		args = append(args, cardID)
	}
	err := s.db.SelectContext(ctx, &rows, q+" ORDER BY position", args...)
	return rows, err
}

func (s *Store) DeleteCard(ctx context.Context, tenant, account, cardID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM cards WHERE tenant_id=? AND account_id=? AND id=?", tenant, account, cardID)
	return err
}

func (s *Store) UpdateCard(ctx context.Context, tenant, account, cardID string, in Card) error {
	_, err := s.db.ExecContext(ctx, "UPDATE cards SET title=?,board=?,shared=?,chart=?,position=? WHERE tenant_id=? AND account_id=? AND id=?", in.Title, in.Board, in.Shared, in.Chart, in.Position, tenant, account, cardID)
	return err
}

func (s *Store) BatchBoardAction(ctx context.Context, tenant, account, board, action string) error {
	prefix := map[string]string{
		"delete":  "DELETE FROM cards",
		"share":   "UPDATE cards SET shared=TRUE",
		"private": "UPDATE cards SET shared=FALSE",
	}[action]
	_, err := s.db.ExecContext(ctx, prefix+" WHERE tenant_id=? AND account_id=? AND board=?", tenant, account, board)
	return err
}

func (s *Store) FindCardPair(ctx context.Context, tenant, account, idA, idB string) ([]Card, error) {
	var rows []Card
	err := s.db.SelectContext(ctx, &rows, "SELECT id,position,board FROM cards WHERE tenant_id=? AND account_id=? AND id IN (?,?)", tenant, account, idA, idB)
	return rows, err
}

func (s *Store) SwapCardPositions(ctx context.Context, first, second Card) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	steps := []struct {
		id  string
		pos int64
	}{
		{first.ID, -first.Position},
		{second.ID, first.Position},
		{first.ID, second.Position},
	}
	for _, step := range steps {
		if _, err = tx.ExecContext(ctx, "UPDATE cards SET position=? WHERE id=?", step.pos, step.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
