package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/logger"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
	redisinfra "github.com/c926694/Forgedata/backend/internal/infra/redis"
	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
)

type App struct {
	Config   config.Config
	Logger   *slog.Logger
	DB       *mysql.Pool
	Cache    *goredis.Client
	RedisOpt asynq.RedisClientOpt
	Modules  Modules
}

func Run(serve func(*App, context.Context) error) (err error) {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := New(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, app.Close())
	}()
	return serve(app, ctx)
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	log := logger.New()
	db, err := mysql.Connect(cfg.MySQL)
	if err != nil {
		return nil, err
	}
	cache, err := redisinfra.Connect(ctx, cfg.Redis)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	redisOpt := redisinfra.AsynqOpt(cfg.Redis)
	modules, err := NewModules(cfg, db, cache, redisOpt)
	if err != nil {
		return nil, errors.Join(err, cache.Close(), db.Close())
	}
	return &App{
		Config:   cfg,
		Logger:   log,
		DB:       db,
		Cache:    cache,
		RedisOpt: redisOpt,
		Modules:  modules,
	}, nil
}

func (a *App) Close() error {
	return errors.Join(a.Cache.Close(), a.DB.Close())
}
