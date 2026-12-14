package development

import (
	"context"
	"database/sql"
	"encoding/json"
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

func (s *Store) ListJobs(ctx context.Context, datasetID string) ([]Job, error) {
	jobs := []Job{}
	err := s.db.SelectContext(ctx, &jobs, "SELECT * FROM jobs WHERE dataset_id=? ORDER BY created_at DESC", datasetID)
	return jobs, err
}

func (s *Store) ListAttempts(ctx context.Context, jobIDs []string) ([]Attempt, error) {
	attempts := []Attempt{}
	if len(jobIDs) == 0 {
		return attempts, nil
	}
	stmt, args, err := sqlx.In("SELECT id,job_id,CAST(business_day AS CHAR) day,state,started_at,finished_at,TIMESTAMPDIFF(MICROSECOND,started_at,finished_at)/1000000 seconds,COALESCE(result,'null') AS result,error,proposal,reviewer,retry_of FROM attempts WHERE job_id IN (?) ORDER BY started_at DESC LIMIT 200", jobIDs)
	if err != nil {
		return nil, err
	}
	err = s.db.SelectContext(ctx, &attempts, stmt, args...)
	return attempts, err
}

func (s *Store) ListCandidates(ctx context.Context, datasetID string) ([]json.RawMessage, error) {
	rows := []json.RawMessage{}
	err := s.db.SelectContext(ctx, &rows, "SELECT JSON_OBJECT('id',id,'name',name,'source',source,'unit',unit,'definition',definition,'sql_text',sql_text,'state',state) FROM candidates WHERE dataset_id=?", datasetID)
	return rows, err
}

func (s *Store) FindLiveJobName(ctx context.Context, datasetID, jobID string) (string, error) {
	var name string
	err := s.db.GetContext(ctx, &name, "SELECT name FROM jobs WHERE dataset_id=? AND id=? AND state='live'", datasetID, jobID)
	return name, err
}

func (s *Store) FindLatestJobID(ctx context.Context, datasetID, name string) (*string, error) {
	var prior *string
	err := s.db.GetContext(ctx, &prior, "SELECT id FROM jobs WHERE dataset_id=? AND name=? ORDER BY created_at DESC LIMIT 1", datasetID, name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return prior, err
}

func (s *Store) InsertJob(ctx context.Context, id, tenant, datasetID, accountID, name, layer, sqlText string, parent, prior *string, hour *int, minRows int) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO jobs(id,tenant_id,dataset_id,account_id,name,layer,sql_text,parent_id,previous_id,schedule_hour,min_rows,state) VALUES(?,?,?,?,?,?,?,?,?,?,?,'draft')", id, tenant, datasetID, accountID, name, layer, sqlText, parent, prior, hour, minRows)
	return err
}

func (s *Store) FindJob(ctx context.Context, tenant, jobID string) (Job, error) {
	var j Job
	err := s.db.GetContext(ctx, &j, "SELECT * FROM jobs WHERE tenant_id=? AND id=?", tenant, jobID)
	return j, err
}

func (s *Store) FindJobByIdentity(ctx context.Context, jobID, datasetID, name string) (Job, error) {
	var j Job
	err := s.db.GetContext(ctx, &j, "SELECT * FROM jobs WHERE id=? AND dataset_id=? AND name=?", jobID, datasetID, name)
	return j, err
}

func (s *Store) PublishJob(ctx context.Context, j Job, outputs []byte) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE jobs SET state='archived' WHERE dataset_id=? AND name=? AND state='live'", j.Dataset, j.Name); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE jobs SET state='live',outputs=? WHERE id=?", outputs, j.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) FindFailedAttemptForReview(ctx context.Context, attemptID, day string) (jobID, errText string, err error) {
	var prev struct{ Job, Error string }
	err = s.db.GetContext(ctx, &prev, "SELECT job_id job,error FROM attempts WHERE id=? AND business_day=? AND state='failed' AND reviewer IS NULL", attemptID, day)
	return prev.Job, prev.Error, err
}

func (s *Store) SaveAttemptProposal(ctx context.Context, attemptID, proposal string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE attempts SET proposal=? WHERE id=?", proposal, attemptID)
	return err
}

func (s *Store) MarkAttemptReviewed(ctx context.Context, attemptID, reviewer string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE attempts SET reviewer=? WHERE id=?", reviewer, attemptID)
	return err
}

func (s *Store) TableSchemaMetadata(ctx context.Context, tableName string) ([]json.RawMessage, int64, error) {
	var fields []json.RawMessage
	if err := s.db.SelectContext(ctx, &fields, "SELECT JSON_OBJECT('attname',COLUMN_NAME,'description',COLUMN_COMMENT,'type',COLUMN_TYPE,'attnotnull',IF(IS_NULLABLE='NO',1,0)) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", tableName); err != nil {
		return nil, 0, err
	}
	var size int64
	if err := s.db.GetContext(ctx, &size, "SELECT DATA_LENGTH+INDEX_LENGTH FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", tableName); err != nil {
		return nil, 0, err
	}
	return fields, size, nil
}

func (s *Store) InsertCandidateMetric(ctx context.Context, id, datasetID, name, source, unit, definition, sqlText string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO candidates(id,dataset_id,name,source,unit,definition,sql_text) VALUES(?,?,?,?,?,?,?)", id, datasetID, name, source, unit, definition, sqlText)
	return err
}

func (s *Store) FindCandidateDataset(ctx context.Context, id string) (string, error) {
	var ds string
	err := s.db.GetContext(ctx, &ds, "SELECT dataset_id FROM candidates WHERE id=?", id)
	return ds, err
}

func (s *Store) UpdateCandidateState(ctx context.Context, id, nextState, priorState string) (int64, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE candidates SET state=? WHERE id=? AND state=?", nextState, id, priorState)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
