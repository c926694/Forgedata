package redis

import (
	"context"
	"fmt"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
)

func Connect(ctx context.Context, cfg config.Redis) (*goredis.Client, error) {
	client := goredis.NewClient(&goredis.Options{Addr: cfg.Addr})
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("连接 Redis %s: %w", cfg.Addr, err)
	}
	return client, nil
}

func AsynqOpt(cfg config.Redis) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{Addr: cfg.Addr}
}
