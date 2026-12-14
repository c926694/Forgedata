package development

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/c926694/Forgedata/backend/internal/infra/metrics"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

var ErrUpstream = errors.New("上游任务尚未完成")

const (
	Task  = "analysis-job"
	Clock = "analysis-clock"
)

type Runner struct {
	Engine   query.Engine
	RedisOpt asynq.RedisClientOpt
}

func (r Runner) Queue(ctx context.Context, j Job, day string, retry *string, scheduled *bool) (string, error) {
	db := r.Engine.App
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
	if _, err := db.ExecContext(ctx, "INSERT INTO attempts(id,job_id,business_day,state,retry_of,scheduled) VALUES(?,?,?,'queued',?,?)", id, j.ID, day, retry, scheduled); err != nil {
		return "", err
	}
	cl := asynq.NewClient(r.RedisOpt)
	defer cl.Close()
	if _, err := cl.Enqueue(asynq.NewTask(Task, []byte(id)), asynq.MaxRetry(0)); err != nil {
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
	db := r.Engine.App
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
		metrics.Jobs.WithLabelValues("development", "failed").Inc()
		_, updateErr := db.ExecContext(ctx, "UPDATE attempts SET state='failed',error=?,finished_at=UTC_TIMESTAMP(6) WHERE id=?", err.Error(), id)
		return updateErr
	}
	b, err := json.Marshal(table)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE attempts SET state='succeeded',batch_id=?,result=?,finished_at=UTC_TIMESTAMP(6) WHERE id=?", scope.Batch, b, id)
	if err == nil {
		metrics.Jobs.WithLabelValues("development", "succeeded").Inc()
	}
	return err
}

// 每分钟检查当日到期任务，允许同一小时的上游任务先完成。
func (r Runner) schedule(ctx context.Context) error {
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	day := now.AddDate(0, 0, -1).Format(time.DateOnly)
	var jobs []Job
	db := r.Engine.App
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
