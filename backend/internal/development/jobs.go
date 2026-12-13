package development

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"time"
)

var ErrUpstream = errors.New("上游任务尚未完成")

const Task = "analysis-job"
const Clock = "analysis-clock"

type Job struct {
	Outputs  *json.RawMessage `json:"outputs,omitempty"`
	ID       string           `json:"id"`
	Tenant   string           `db:"tenant_id" json:"-"`
	Dataset  string           `db:"dataset_id" json:"datasetId"`
	Author   string           `db:"account_id" json:"-"`
	Name     string           `json:"name"`
	Layer    string           `json:"layer"`
	SQL      string           `db:"sql_text" json:"sql_text"`
	Parent   *string          `db:"parent_id" json:"parent_id"`
	Previous *string          `db:"previous_id" json:"previous_id"`
	Hour     *int             `db:"schedule_hour" json:"schedule_hour"`
	Min      int              `db:"min_rows" json:"min_rows"`
	State    string           `json:"state"`
	Created  time.Time        `db:"created_at" json:"created_at"`
	Inputs   []string         `json:"inputs"`
}
type Attempt struct {
	ID       string          `json:"id"`
	Job      string          `db:"job_id" json:"job_id"`
	Day      string          `db:"day" json:"business_day"`
	State    string          `json:"state"`
	Started  time.Time       `db:"started_at" json:"started_at"`
	Finished *time.Time      `db:"finished_at" json:"finished_at"`
	Seconds  *float64        `json:"seconds"`
	Result   json.RawMessage `json:"result"`
	Error    *string         `json:"error"`
	Proposal *string         `json:"proposal"`
	Reviewer *string         `json:"reviewer"`
	Retry    *string         `db:"retry_of" json:"retry_of"`
}
type Runner struct{ Engine query.Engine }

func (r Runner) Queue(ctx context.Context, j Job, day string, retry *string, scheduled *bool) (string, error) {
	db := r.Engine.DB.App
	if j.Parent != nil {
		var ready bool
		if err := db.GetContext(ctx, &ready, "SELECT EXISTS(SELECT 1 FROM attempts WHERE job_id=? AND business_day=? AND state='succeeded')", *j.Parent, day); err != nil {
			return "", err
		}
		if !ready {
			return "", ErrUpstream
		}
	}
	id := uuid.NewString()
	_, err := db.ExecContext(ctx, "INSERT INTO attempts(id,job_id,business_day,state,retry_of,scheduled) VALUES(?,?,?,'queued',?,?)", id, j.ID, day, retry, scheduled)
	if err != nil {
		return "", err
	}
	cl := asynq.NewClient(imports.Queue())
	defer cl.Close()
	_, err = cl.Enqueue(asynq.NewTask(Task, []byte(id)), asynq.MaxRetry(0))
	if err != nil {
		_, updateErr := db.ExecContext(ctx, "UPDATE attempts SET state='failed',error='任务入队失败',finished_at=UTC_TIMESTAMP(6) WHERE id=?", id)
		return "", errors.Join(err, updateErr)
	}
	return id, nil
}
func (r Runner) ProcessTask(ctx context.Context, t *asynq.Task) error {
	if t.Type() == Clock {
		return r.schedule(ctx)
	}
	id := string(t.Payload())
	db := r.Engine.DB.App
	var a struct{ Job, Day string }
	if err := db.GetContext(ctx, &a, "SELECT job_id job,CAST(business_day AS CHAR) day FROM attempts WHERE id=? AND state='queued'", id); err != nil {
		return err
	}
	var job Job
	if err := db.GetContext(ctx, &job, "SELECT * FROM jobs WHERE id=?", a.Job); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "UPDATE attempts SET state='running' WHERE id=?", id); err != nil {
		return err
	}
	var scope query.Scope
	scope.Tenant, scope.Dataset, scope.Day = job.Tenant, job.Dataset, a.Day
	err := db.GetContext(ctx, &scope.Batch, "SELECT active_batch FROM datasets WHERE tenant_id=? AND id=?", job.Tenant, job.Dataset)
	if err == nil {
		scope.Outputs, err = r.Engine.Outputs(ctx, scope)
	}
	var table query.Table
	if err == nil {
		table, err = r.Engine.Execute(ctx, scope, job.SQL)
	}
	if err == nil && len(table.Rows) < job.Min {
		err = fmt.Errorf("返回 %d 行，最低要求 %d 行", len(table.Rows), job.Min)
	}
	if err != nil {
		_, updateErr := db.ExecContext(ctx, "UPDATE attempts SET state='failed',error=?,finished_at=UTC_TIMESTAMP(6) WHERE id=?", err.Error(), id)
		return updateErr
	}
	b, err := json.Marshal(table)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE attempts SET state='succeeded',batch_id=?,result=?,finished_at=UTC_TIMESTAMP(6) WHERE id=?", scope.Batch, b, id)
	return err
}

// 每分钟检查当日到期任务，允许同一小时的上游任务先完成。
func (r Runner) schedule(ctx context.Context) error {
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	day := now.AddDate(0, 0, -1).Format(time.DateOnly)
	var jobs []Job
	db := r.Engine.DB.App
	if err := db.SelectContext(ctx, &jobs, "SELECT * FROM jobs WHERE state='live' AND schedule_hour<=?", now.Hour()); err != nil {
		return err
	}
	scheduled := true
	for _, j := range jobs {
		var exists bool
		if err := db.GetContext(ctx, &exists, "SELECT EXISTS(SELECT 1 FROM attempts WHERE job_id=? AND business_day=? AND scheduled=1)", j.ID, day); err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := r.Queue(ctx, j, day, nil, &scheduled); err != nil && !errors.Is(err, ErrUpstream) {
			return err
		}
	}
	return nil
}
