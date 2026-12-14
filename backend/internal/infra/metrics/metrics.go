package metrics

import (
	"context"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jmoiron/sqlx"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	Runs = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "forgedata_runs_total",
		Help: "按来源和状态统计执行次数",
	}, []string{"origin", "status"})
	StageDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "forgedata_stage_duration_seconds",
		Help:    "各问数阶段耗时",
		Buckets: []float64{0.01, 0.05, 0.1, 0.3, 1, 2.5, 5, 10, 20, 45, 90},
	}, []string{"stage", "status"})
	Tokens = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "forgedata_model_tokens_total",
		Help: "模型输入和输出 Token 数量",
	}, []string{"direction"})
	Queries = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "forgedata_queries_total",
		Help: "按缓存命中情况统计查询次数",
	}, []string{"hit"})
	LastPublication = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "forgedata_last_publication_timestamp_seconds",
		Help: "最近数据发布时间",
	}, []string{"dataset"})
	QueuedJobs = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "forgedata_queued_jobs",
		Help: "待处理任务数",
	}, []string{"queue"})
	OldestJobWait = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "forgedata_oldest_job_wait_seconds",
		Help: "最早任务等待时间",
	}, []string{"queue"})
	Jobs = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "forgedata_jobs_total",
		Help: "后台任务执行结果",
	}, []string{"queue", "status"})
)

func ObserveStage(stage string, start time.Time, err error) {
	status := "success"
	if err != nil {
		status = "failed"
	}
	StageDuration.WithLabelValues(stage, status).Observe(time.Since(start).Seconds())
}

// StartCollector 周期刷新数据发布时间与后台队列积压指标，供 Prometheus 与告警规则采集。
func StartCollector(ctx context.Context, db *sqlx.DB, redisOpt asynq.RedisClientOpt) {
	inspector := asynq.NewInspector(redisOpt)
	collect := func() {
		var datasets []struct {
			Name      string    `db:"name"`
			Published time.Time `db:"last_published_at"`
		}
		if err := db.SelectContext(ctx, &datasets, "SELECT name,last_published_at FROM datasets WHERE last_published_at IS NOT NULL"); err != nil {
			slog.Error("采集数据发布时间失败", "error", err)
		} else {
			LastPublication.Reset()
			for _, d := range datasets {
				LastPublication.WithLabelValues(d.Name).Set(float64(d.Published.UTC().Unix()))
			}
		}
		queues, err := inspector.Queues()
		if err != nil {
			slog.Error("采集后台队列列表失败", "error", err)
			return
		}
		if len(queues) == 0 {
			queues = []string{"default"}
		}
		QueuedJobs.Reset()
		OldestJobWait.Reset()
		for _, q := range queues {
			info, err := inspector.GetQueueInfo(q)
			if err != nil {
				QueuedJobs.WithLabelValues(q).Set(0)
				OldestJobWait.WithLabelValues(q).Set(0)
				continue
			}
			QueuedJobs.WithLabelValues(q).Set(float64(info.Pending))
			OldestJobWait.WithLabelValues(q).Set(info.Latency.Seconds())
		}
	}
	collect()
	go func() {
		defer inspector.Close()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				collect()
			}
		}
	}()
}
