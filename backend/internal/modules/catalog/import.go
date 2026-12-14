package catalog

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/metrics"
	"github.com/c926694/Forgedata/backend/internal/modules/retrieval"
	"github.com/hibiken/asynq"
	"github.com/jmoiron/sqlx"
)

const ImportTask = "dataset-import"

var importColumns = []string{"order_id", "store", "country", "sku", "product", "channel", "occurred_on", "quantity", "unit_price"}

type ImportWorker struct {
	DB  *sqlx.DB
	Cfg config.Config
}

func (w ImportWorker) ProcessTask(ctx context.Context, t *asynq.Task) error {
	id := string(t.Payload())
	var dataset string
	if err := w.DB.GetContext(ctx, &dataset, "SELECT dataset_id FROM batches WHERE id=? AND status='queued'", id); err != nil {
		return err
	}
	if _, err := w.DB.ExecContext(ctx, "UPDATE batches SET status='running' WHERE id=?", id); err != nil {
		return err
	}
	err := w.publish(ctx, id, dataset)
	if err != nil {
		metrics.Jobs.WithLabelValues("import", "failed").Inc()
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		_, statusErr := w.DB.ExecContext(cleanup, "UPDATE batches SET status='failed',error=LEFT(?,512) WHERE id=?", err.Error(), id)
		_, removeErr := w.DB.ExecContext(cleanup, "DELETE FROM retail_lines WHERE batch_id=?", id)
		return errors.Join(err, statusErr, removeErr)
	}
	metrics.Jobs.WithLabelValues("import", "succeeded").Inc()
	var datasetName string
	if w.DB.GetContext(ctx, &datasetName, "SELECT name FROM datasets WHERE id=?", dataset) == nil && datasetName != "" {
		metrics.LastPublication.WithLabelValues(datasetName).Set(float64(time.Now().UTC().Unix()))
	}
	return os.Remove(w.Cfg.ImportFile(id))
}

// 明细按批写入，全部成功后才切换数据集的可见批次。
func (w ImportWorker) publish(ctx context.Context, id, dataset string) error {
	f, err := os.Open(w.Cfg.ImportFile(id))
	if err != nil {
		return err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	header, err := reader.Read()
	if err != nil {
		return err
	}
	if !slices.Equal(header, importColumns) {
		return errors.New("交易明细表头与导入规范不符")
	}
	total := 0
	const batchSize = 1000
	for {
		args := make([]any, 0, 10*batchSize)
		for range batchSize {
			row, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			args = append(args, id)
			for _, value := range row {
				args = append(args, value)
			}
		}
		if len(args) == 0 {
			break
		}
		count := len(args) / 10
		stmt := "INSERT INTO retail_lines(batch_id," + strings.Join(importColumns, ",") + ") VALUES " + strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?,?,?,?,?),", count), ",")
		if _, err = w.DB.ExecContext(ctx, stmt, args...); err != nil {
			return fmt.Errorf("第 %d 行开始的批次导入失败: %w", total+1, err)
		}
		total += count
	}
	if total == 0 {
		return errors.New("没有交易数据")
	}
	if err := retrieval.Values(ctx, w.DB, id); err != nil {
		return err
	}
	tx, err := w.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE batches SET status='published',row_count=?,data_at=(SELECT MAX(occurred_on) FROM retail_lines WHERE batch_id=?) WHERE id=?", total, id, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE datasets SET active_batch=?,last_published_at=UTC_TIMESTAMP() WHERE id=?", id, dataset); err != nil {
		return err
	}
	return tx.Commit()
}
