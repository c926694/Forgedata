package mysql

import (
	"errors"
	"fmt"
	"time"

	"github.com/c926694/Forgedata/backend/internal/config"
	driver "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

// Pool 同时维护应用读写连接池与分析只读连接池。
type Pool struct {
	App    *sqlx.DB
	Reader *sqlx.DB
}

func Connect(cfg config.MySQL) (*Pool, error) {
	app, err := open(cfg.Addr, cfg.DBName, cfg.AppUser, cfg.AppPassword, 12, false)
	if err != nil {
		return nil, fmt.Errorf("连接应用数据库: %w", err)
	}
	reader, err := open(cfg.Addr, cfg.DBName, cfg.ReaderUser, cfg.ReaderPassword, 5, true)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("连接只读数据库: %w", err), app.Close())
	}
	return &Pool{App: app, Reader: reader}, nil
}

func open(addr, dbName, user, password string, maxOpen int, readOnly bool) (*sqlx.DB, error) {
	c := driver.NewConfig()
	c.Net = "tcp"
	c.Addr = addr
	c.User = user
	c.Passwd = password
	c.DBName = dbName
	c.ClientFoundRows = true
	c.ParseTime = true
	c.Timeout = 3 * time.Second
	if readOnly {
		c.Params = map[string]string{"max_execution_time": "8000"}
	}
	db, err := sqlx.Connect("mysql", c.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

func (p *Pool) Close() error {
	return errors.Join(p.App.Close(), p.Reader.Close())
}
