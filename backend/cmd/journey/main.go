package main

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/mysql"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := mysql.Connect(cfg.MySQL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := publish(db.App.DB); err != nil {
		log.Fatal(err)
	}
}

func publish(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"journey_lines", "campaign_sales", "campaign_audiences"} {
		if err = load(tx, table); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return tx.Commit()
}

func load(tx *sql.Tx, table string) error {
	f, err := os.Open("../.local/" + table + ".csv")
	if err != nil {
		return err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = 8
	if table == "campaign_audiences" {
		reader.FieldsPerRecord = 10
	}
	row := "(" + strings.TrimSuffix(strings.Repeat("?,", reader.FieldsPerRecord), ",") + ")"
	if table == "journey_lines" {
		row = "(?,?,?,?,?,?,?,NULLIF(?,''))"
	}
	total := 0
	for {
		args := make([]any, 0, reader.FieldsPerRecord*1000)
		for len(args) < cap(args) {
			record, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			for _, value := range record {
				args = append(args, value)
			}
		}
		if len(args) == 0 {
			break
		}
		count := len(args) / reader.FieldsPerRecord
		// 三张公开样本表在同一事务中刷新，读取方只会看到完整批次。
		if total == 0 {
			if _, err = tx.Exec("DELETE FROM " + table); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("INSERT INTO "+table+" VALUES "+strings.TrimSuffix(strings.Repeat(row+",", count), ","), args...); err != nil {
			return err
		}
		total += count
	}
	if total == 0 {
		return fmt.Errorf("交易文件为空")
	}
	log.Println(table, total)
	return nil
}
