package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/c926694/Forgedata/backend/internal/development"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"time"
)

func (s *Server) developmentRoutes(api *gin.RouterGroup) {
	group := api.Group("/admin/development", admin)
	group.GET("/:id", s.jobs)
	group.GET("/:id/assets", s.assets)
	group.POST("/metrics/submit", s.submitMetric)
	group.POST("/metrics/review", s.reviewMetric)
	group.POST("/save", s.saveJob)
	group.POST("/action", s.jobAction)
}
func (s *Server) jobs(c *gin.Context) {
	d, ok := s.getDataset(c, c.Param("id"))
	if !ok {
		return
	}
	jobs := []development.Job{}
	if failed(c, s.App.SelectContext(c, &jobs, "SELECT * FROM jobs WHERE dataset_id=? ORDER BY created_at DESC", d.ID)) {
		return
	}
	ids := []string{}
	for i, j := range jobs {
		ids = append(ids, j.ID)
		jobs[i].Inputs = []string{"retail_lines"}
	}
	attempts := []development.Attempt{}
	if len(ids) > 0 {
		stmt, args, err := sqlx.In("SELECT id,job_id,CAST(business_day AS CHAR) day,state,started_at,finished_at,TIMESTAMPDIFF(MICROSECOND,started_at,finished_at)/1000000 seconds,COALESCE(result,'null') AS result,error,proposal,reviewer,retry_of FROM attempts WHERE job_id IN (?) ORDER BY started_at DESC LIMIT 200", ids)
		if failed(c, err) || failed(c, s.App.SelectContext(c, &attempts, stmt, args...)) {
			return
		}
	}
	scope, err := s.Agent.Engine.Scope(c, principal(c), d.ID)
	if failed(c, err) {
		return
	}
	candidates := []json.RawMessage{}
	if failed(c, s.App.SelectContext(c, &candidates, "SELECT JSON_OBJECT('id',id,'name',name,'source',source,'unit',unit,'definition',definition,'sql_text',sql_text,'state',state) FROM candidates WHERE dataset_id=?", d.ID)) {
		return
	}
	c.JSON(200, gin.H{"jobs": jobs, "attempts": attempts, "catalog": sources(scope), "usage": gin.H{}, "candidates": candidates})
}
func (s *Server) saveJob(c *gin.Context) {
	var in struct {
		Dataset string  `json:"datasetId" binding:"required,uuid"`
		Name    string  `binding:"required,max=120"`
		Layer   string  `binding:"required,max=40"`
		SQL     string  `binding:"required,max=16000"`
		Min     int     `json:"minRows" binding:"min=0,max=500"`
		Hour    *int    `binding:"omitempty,min=0,max=23"`
		Parent  *string `binding:"omitempty,uuid"`
	}
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	scope, err := s.Agent.Engine.Scope(c, p, in.Dataset)
	if failed(c, err) {
		return
	}
	scope.Day = time.Now().Format(time.DateOnly)
	if err = s.Agent.Engine.Check(c, scope, in.SQL); err != nil {
		fail(c, 400, err.Error())
		return
	}
	if in.Parent != nil {
		var name string
		if failed(c, s.App.GetContext(c, &name, "SELECT name FROM jobs WHERE dataset_id=? AND id=? AND state='live'", in.Dataset, *in.Parent)) {
			return
		}
		if name == in.Name {
			fail(c, 400, "不能依赖同名任务")
			return
		}
	}
	var prior *string
	err = s.App.GetContext(c, &prior, "SELECT id FROM jobs WHERE dataset_id=? AND name=? ORDER BY created_at DESC LIMIT 1", in.Dataset, in.Name)
	if !errors.Is(err, sql.ErrNoRows) && failed(c, err) {
		return
	}
	id := uuid.NewString()
	_, err = s.App.ExecContext(c, "INSERT INTO jobs(id,tenant_id,dataset_id,account_id,name,layer,sql_text,parent_id,previous_id,schedule_hour,min_rows,state) VALUES(?,?,?,?,?,?,?,?,?,?,?,'draft')", id, p.Tenant, in.Dataset, p.Account, in.Name, in.Layer, in.SQL, in.Parent, prior, in.Hour, in.Min)
	if !failed(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}
func (s *Server) jobAction(c *gin.Context) {
	var in struct {
		ID      string `binding:"required,uuid"`
		Action  string `binding:"required,oneof=publish run diagnose approve return"`
		Day     string `binding:"required,datetime=2006-01-02"`
		Attempt string
	}
	if !bind(c, &in) {
		return
	}
	var j development.Job
	p := principal(c)
	if failed(c, s.App.GetContext(c, &j, "SELECT * FROM jobs WHERE tenant_id=? AND id=?", p.Tenant, in.ID)) {
		return
	}
	if in.Action == "publish" {
		if j.State != "draft" {
			fail(c, 400, "需要草稿版本")
			return
		}
		if !failed(c, s.publish(c, j)) {
			c.JSON(200, gin.H{"id": j.ID})
		}
		return
	}
	if j.State != "live" {
		fail(c, 400, "需要上线版本")
		return
	}
	runner := development.Runner{Engine: s.Agent.Engine}
	var retry *string
	if in.Action != "run" {
		var prev struct{ Job, Error string }
		if failed(c, s.App.GetContext(c, &prev, "SELECT job_id job,error FROM attempts WHERE id=? AND business_day=? AND state='failed' AND reviewer IS NULL", in.Attempt, in.Day)) {
			return
		}
		var original development.Job
		if failed(c, s.App.GetContext(c, &original, "SELECT * FROM jobs WHERE id=? AND dataset_id=? AND name=?", prev.Job, j.Dataset, j.Name)) {
			return
		}
		if in.Action == "diagnose" {
			proposal, err := s.Agent.Diagnose(c.Request.Context(), gin.H{"error": prev.Error, "original": original, "current": j, "day": in.Day})
			if failed(c, err) {
				return
			}
			_, err = s.App.ExecContext(c, "UPDATE attempts SET proposal=? WHERE id=?", proposal, in.Attempt)
			if !failed(c, err) {
				c.JSON(200, gin.H{"id": in.Attempt})
			}
			return
		}
		if in.Action == "approve" {
			retry = &in.Attempt
		}
	}
	id := in.Attempt
	if in.Action != "return" {
		var err error
		id, err = runner.Queue(c, j, in.Day, retry, nil)
		if err != nil {
			fail(c, 400, err.Error())
			return
		}
	}
	if in.Action != "run" {
		_, err := s.App.ExecContext(c, "UPDATE attempts SET reviewer=? WHERE id=?", p.Account, in.Attempt)
		if failed(c, err) {
			return
		}
	}
	c.JSON(200, gin.H{"id": id})
}
func (s *Server) publish(c *gin.Context, j development.Job) error {
	scope, err := s.Agent.Engine.Scope(c, principal(c), j.Dataset)
	if err != nil {
		return err
	}
	scope.Day = time.Now().Format(time.DateOnly)
	cols, err := s.Agent.Engine.Describe(c, scope, j.SQL)
	if err != nil {
		return err
	}
	outputs := []gin.H{}
	for _, col := range cols {
		outputs = append(outputs, gin.H{"name": col.Key, "type": col.Type})
	}
	raw, err := json.Marshal(outputs)
	if err != nil {
		return err
	}
	tx, err := s.App.BeginTxx(c, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(c, "UPDATE jobs SET state='archived' WHERE dataset_id=? AND name=? AND state='live'", j.Dataset, j.Name); err != nil {
		return err
	}
	if _, err = tx.ExecContext(c, "UPDATE jobs SET state='live',outputs=? WHERE id=?", raw, j.ID); err != nil {
		return err
	}
	return tx.Commit()
}
