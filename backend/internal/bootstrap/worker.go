package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/c926694/Forgedata/backend/internal/agent/eval"
	"github.com/c926694/Forgedata/backend/internal/infra/metrics"
	"github.com/c926694/Forgedata/backend/internal/modules/catalog"
	"github.com/c926694/Forgedata/backend/internal/modules/development"
	"github.com/c926694/Forgedata/backend/internal/modules/retrieval"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/sync/errgroup"
)

func (a *App) RunWorker(ctx context.Context) error {
	if err := retrieval.Catalog(ctx); err != nil {
		return fmt.Errorf("初始化检索目录: %w", err)
	}
	metrics.StartCollector(ctx, a.DB.App, a.RedisOpt)

	metricsListener, err := net.Listen("tcp", a.Config.WorkerMetrics)
	if err != nil {
		return fmt.Errorf("监听监控地址 %q: %w", a.Config.WorkerMetrics, err)
	}
	defer metricsListener.Close()

	metricsServer := &http.Server{
		Handler:           promhttp.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	mux := asynq.NewServeMux()
	mux.HandleFunc(eval.Task, a.Modules.Evaluator.Evaluate)
	runner := a.Modules.Development.Runner()
	mux.Handle(development.Task, runner)
	mux.Handle(development.Clock, runner)
	mux.Handle(catalog.ImportTask, catalog.ImportWorker{DB: a.DB.App, Cfg: a.Config})

	scheduler := asynq.NewScheduler(a.RedisOpt, nil)
	if _, err := scheduler.Register("@every 1m", asynq.NewTask(development.Clock, nil)); err != nil {
		return err
	}
	if err := scheduler.Start(); err != nil {
		return err
	}
	defer scheduler.Shutdown()

	asynqServer := asynq.NewServer(a.RedisOpt, asynq.Config{Concurrency: 2})

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	group, groupCtx := errgroup.WithContext(runCtx)
	group.Go(func() error {
		defer cancel()
		err := metricsServer.Serve(metricsListener)
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	})
	group.Go(func() error {
		defer cancel()
		return asynqServer.Run(mux)
	})
	group.Go(func() error {
		<-groupCtx.Done()
		asynqServer.Shutdown()
		shutdownCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			return errors.Join(err, metricsServer.Close())
		}
		return nil
	})
	a.Logger.Info("Worker 服务已启动", "metrics_addr", metricsListener.Addr().String())
	return group.Wait()
}
