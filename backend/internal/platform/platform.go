package platform

import (
	"context"
	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"log"
	"os"
	"time"
)

type DB struct {
	App, Reader *sqlx.DB
	Cache       *redis.Client
}

func Env(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatal("缺少配置 " + k)
	}
	return v
}
func Open() *DB {
	if err := godotenv.Load("../.env"); err != nil && !os.IsNotExist(err) {
		log.Fatal(err)
	}
	d := &DB{connect("app", Env("MYSQL_PASSWORD"), 12), connect("reader", Env("READER_PASSWORD"), 5), redis.NewClient(&redis.Options{Addr: RedisAddr})}
	if err := d.Cache.Ping(context.Background()).Err(); err != nil {
		log.Fatal(err)
	}
	return d
}

const RedisAddr = "127.0.0.1:26479"

func connect(user, password string, n int) *sqlx.DB {
	c := mysql.NewConfig()
	c.Net = "tcp"
	c.Addr = "127.0.0.1:24306"
	c.User = user
	c.Passwd = password
	c.DBName = "forgedata"
	c.ClientFoundRows = true
	c.ParseTime = true
	c.Timeout = 3 * time.Second
	if user == "reader" {
		c.Params = map[string]string{"max_execution_time": "8000"}
	}
	db := sqlx.MustConnect("mysql", c.FormatDSN())
	db.SetMaxOpenConns(n)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db
}
func (d *DB) Close() { d.App.Close(); d.Reader.Close(); d.Cache.Close() }
