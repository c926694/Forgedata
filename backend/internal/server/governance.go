package server

import (
	"database/sql"
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jmoiron/sqlx"
	"os"
	"strings"
	"time"
)

func (s *Server) governance(c *gin.Context) {
	d, ok := s.getDataset(c, c.Param("id"))
	if !ok {
		return
	}
	p := principal(c)
	tasks, requests := []json.RawMessage{}, []json.RawMessage{}
	if failed(c, s.App.SelectContext(c, &tasks, "SELECT JSON_OBJECT('id',id,'created_at',created_at,'row_count',row_count,'source_name',source_name,'status',status,'error',error) FROM batches WHERE dataset_id=? ORDER BY created_at DESC LIMIT 100", d.ID)) {
		return
	}
	if failed(c, s.App.SelectContext(c, &requests, "SELECT JSON_OBJECT('id',id,'batch_id',batch_id,'status',status,'reason',reason,'replacement',replacement) FROM recoveries WHERE dataset_id=?", d.ID)) {
		return
	}
	var runs, ratings json.RawMessage
	if failed(c, s.App.GetContext(c, &runs, "SELECT JSON_OBJECT('total',COUNT(*),'successes',COUNT(IF(status='succeeded',1,NULL))) FROM runs WHERE tenant_id=? AND dataset_id=?", p.Tenant, d.ID)) {
		return
	}
	var ids []string
	if failed(c, s.App.SelectContext(c, &ids, "SELECT run_id FROM feedback")) {
		return
	}
	ratings = json.RawMessage(`{"total":0,"positive":0}`)
	if len(ids) > 0 {
		q, args, err := sqlx.In("SELECT id FROM runs WHERE tenant_id=? AND id IN (?)", p.Tenant, ids)
		if failed(c, err) || failed(c, s.App.SelectContext(c, &ids, q, args...)) {
			return
		}
		if len(ids) > 0 {
			q, args, err = sqlx.In("SELECT JSON_OBJECT('total',COUNT(*),'positive',COUNT(IF(rating=1,1,NULL))) FROM feedback WHERE run_id IN (?)", ids)
			if failed(c, err) || failed(c, s.App.GetContext(c, &ratings, q, args...)) {
				return
			}
		}
	}
	out := gin.H{"tasks": tasks, "requests": requests, "runs": runs, "feedback": ratings}
	var checks json.RawMessage
	err := s.App.GetContext(c, &checks, "SELECT report->'$.profiles' FROM evaluations WHERE dataset_id=? AND status='completed' ORDER BY finished_at DESC LIMIT 1", d.ID)
	if err == nil {
		out["checks"] = checks
	} else if err != sql.ErrNoRows && failed(c, err) {
		return
	}
	scope, err := s.Agent.Engine.Scope(c, p, d.ID)
	if failed(c, err) {
		return
	}
	inventory := []gin.H{}
	for _, src := range sources(scope) {
		name := src["asset"].(string)
		fields := src["columns"].(map[string]string)
		item := gin.H{"asset": name, "fields": fields}
		var record struct {
			Domain, Process, Owner string
			Fields                 []byte
		}
		err = s.App.GetContext(c, &record, "SELECT domain,process,owner,fields FROM assignments WHERE tenant_id=? AND asset=?", p.Tenant, name)
		drift := []gin.H{}
		if err == nil {
			item["assignment"] = gin.H{"domain": record.Domain, "process": record.Process, "owner": record.Owner}
			var before map[string]string
			if failed(c, json.Unmarshal(record.Fields, &before)) {
				return
			}
			keys := map[string]bool{}
			for k := range before {
				keys[k] = true
			}
			for k := range fields {
				keys[k] = true
			}
			for k := range keys {
				if before[k] != fields[k] {
					affected := []string{}
					for _, m := range scope.Catalog {
						if strings.Contains(m.Formula, k) {
							affected = append(affected, m.Name)
						}
					}
					drift = append(drift, gin.H{"field": k, "before": before[k], "after": fields[k], "metrics": affected})
				}
			}
		} else if err != sql.ErrNoRows && failed(c, err) {
			return
		}
		item["drift"] = drift
		inventory = append(inventory, item)
	}
	out["inventory"] = inventory
	c.JSON(200, out)
}
func (s *Server) assign(c *gin.Context) {
	var in struct{ Asset, Domain, Process, DatasetID, Owner string }
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	scope, err := s.Agent.Engine.Scope(c, p, in.DatasetID)
	if failed(c, err) {
		return
	}
	var owner string
	if failed(c, s.App.GetContext(c, &owner, "SELECT account_id FROM memberships WHERE tenant_id=? AND account_id=?", p.Tenant, in.Owner)) {
		return
	}
	for _, src := range sources(scope) {
		if src["asset"] == in.Asset {
			raw, err := json.Marshal(src["columns"])
			if failed(c, err) {
				return
			}
			_, err = s.App.ExecContext(c, "INSERT INTO assignments(tenant_id,asset,domain,process,owner,fields) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE domain=?,process=?,owner=?,fields=?", p.Tenant, in.Asset, in.Domain, in.Process, owner, raw, in.Domain, in.Process, owner, raw)
			if !failed(c, err) {
				c.Status(204)
			}
			return
		}
	}
	fail(c, 404, "未找到数据资产")
}
func (s *Server) recoverBatch(c *gin.Context) {
	var in struct {
		ID, Batch, Reason string
		Approve           bool
	}
	if !bind(c, &in) {
		return
	}
	var dataset string
	if in.ID == "" {
		if failed(c, s.App.GetContext(c, &dataset, "SELECT dataset_id FROM batches WHERE id=? AND status='failed'", in.Batch)) {
			return
		}
		if _, ok := s.getDataset(c, dataset); !ok {
			return
		}
		_, err := s.App.ExecContext(c, "INSERT INTO recoveries(id,dataset_id,batch_id,reason) VALUES(?,?,?,?)", uuid.NewString(), dataset, in.Batch, in.Reason)
		if !failed(c, err) {
			c.Status(204)
		}
		return
	}
	if failed(c, s.App.QueryRowContext(c, "SELECT dataset_id,batch_id FROM recoveries WHERE id=? AND status='pending'", in.ID).Scan(&dataset, &in.Batch)) {
		return
	}
	if _, ok := s.getDataset(c, dataset); !ok {
		return
	}
	state := "returned"
	var next *string
	if in.Approve {
		id := uuid.NewString()
		if failed(c, os.Link(imports.File(in.Batch), imports.File(id))) {
			return
		}
		next = &id
		state = "queued"
	}
	tx, err := s.App.BeginTxx(c, nil)
	if failed(c, err) {
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(c, "UPDATE recoveries SET status=?,replacement=?,reviewer=? WHERE id=? AND status='pending'", state, next, principal(c).Account, in.ID)
	if failed(c, err) {
		return
	}
	n, err := res.RowsAffected()
	if failed(c, err) {
		return
	}
	if n == 0 {
		fail(c, 409, "该申请已处理")
		return
	}
	if next != nil {
		_, err = tx.ExecContext(c, "INSERT INTO batches(id,dataset_id,status,source_name) VALUES(?,?,'queued','retail.csv')", *next, dataset)
		if failed(c, err) {
			return
		}
	}
	if failed(c, tx.Commit()) {
		return
	}
	if next != nil {
		client := asynq.NewClient(imports.Queue())
		defer client.Close()
		_, err = client.Enqueue(asynq.NewTask(imports.Task, []byte(*next)), asynq.MaxRetry(0), asynq.Timeout(30*time.Minute))
		if failed(c, err) {
			return
		}
	}
	c.Status(204)
}
