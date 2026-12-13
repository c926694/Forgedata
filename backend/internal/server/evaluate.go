package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"time"
)

func (s *Server) evaluations(c *gin.Context) {
	p := principal(c)
	if c.Request.Method == "GET" {
		rows := []json.RawMessage{}
		if !failed(c, s.App.SelectContext(c, &rows, "SELECT JSON_OBJECT('id',id,'name',name,'dataset_id',dataset_id,'batch_id',batch_id,'status',status,'report',report,'error',error,'created_at',created_at,'finished_at',finished_at) FROM evaluations WHERE tenant_id=? ORDER BY created_at DESC LIMIT 30", p.Tenant)) {
			c.JSON(200, rows)
		}
		return
	}
	var in struct {
		Name      string       `binding:"required,max=160"`
		DatasetID string       `binding:"required,uuid"`
		Cases     []agent.Case `binding:"min=1,max=25,dive"`
	}
	if !bind(c, &in) {
		return
	}
	scope, err := s.Agent.Engine.Scope(c, p, in.DatasetID)
	if failed(c, err) {
		return
	}
	raw, err := json.Marshal(in.Cases)
	if failed(c, err) {
		return
	}
	id := uuid.NewString()
	_, err = s.App.ExecContext(c, "INSERT INTO evaluations(id,tenant_id,account_id,dataset_id,batch_id,name,cases,status) VALUES(?,?,?,?,?,?,?,'queued')", id, p.Tenant, p.Account, in.DatasetID, scope.Batch, in.Name, raw)
	if failed(c, err) {
		return
	}
	client := asynq.NewClient(imports.Queue())
	defer client.Close()
	_, err = client.Enqueue(asynq.NewTask(agent.Evaluation, []byte(id)), asynq.MaxRetry(0), asynq.Timeout(2*time.Hour))
	if err != nil {
		_, updateErr := s.App.ExecContext(c, "UPDATE evaluations SET status='failed',error=? WHERE id=?", err.Error(), id)
		if !failed(c, updateErr) {
			failed(c, err)
		}
		return
	}
	c.JSON(202, gin.H{"id": id})
}
