package server

import (
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"time"
)

func (s *Server) queryRoutes(api *gin.RouterGroup) {
	api.GET("/catalog/:id", s.catalog)
	api.GET("/sources/:id", s.sources)
	api.GET("/sql/scripts", s.scripts)
	api.GET("/sql/history/:id", s.scripts)
	api.POST("/sql/scripts", s.saveSQL)
	api.POST("/sql/execute", s.executeSQL)
}
func (s *Server) catalog(c *gin.Context) {
	d, ok := s.getDataset(c, c.Param("id"))
	if !ok {
		return
	}
	var date *time.Time
	if d.Batch != nil && failed(c, s.App.GetContext(c, &date, "SELECT data_at FROM batches WHERE id=?", *d.Batch)) {
		return
	}
	dimensions := []gin.H{}
	for _, f := range query.Dimensions {
		dimensions = append(dimensions, gin.H{"field": f, "name": query.Columns[f], "description": query.Columns[f], "aliases": []string{}, "enabled": true})
	}
	metrics := query.Metrics
	if d.Batch != nil {
		scope, err := s.Agent.Engine.Scope(c, principal(c), d.ID)
		if failed(c, err) {
			return
		}
		metrics = scope.Catalog
		if scope.Document != nil {
			dimensions = nil
			for _, v := range scope.Document.Dimensions {
				dimensions = append(dimensions, gin.H(v))
			}
		}
	}
	c.JSON(200, gin.H{"dataset": d, "snapshot": gin.H{"id": d.Batch, "metrics": metrics, "dimensions": dimensions, "data_at": date}})
}
func (s *Server) sources(c *gin.Context) {
	if _, ok := s.getDataset(c, c.Param("id")); !ok {
		return
	}
	scope, err := s.Agent.Engine.Scope(c, principal(c), c.Param("id"))
	if !failed(c, err) {
		c.JSON(200, sources(scope))
	}
}

type saved struct {
	ID      string    `json:"id"`
	Dataset *string   `db:"dataset_id" json:"dataset_id"`
	Name    *string   `json:"name"`
	Text    string    `db:"query_text" json:"query_text"`
	SQL     string    `db:"statement" json:"sql"`
	Count   *int      `db:"row_count" json:"row_count"`
	Elapsed *int      `db:"elapsed_ms" json:"elapsed_ms"`
	Created time.Time `db:"created_at" json:"created_at"`
}

func (s *Server) scripts(c *gin.Context) {
	p := principal(c)
	args := []any{p.Tenant, p.Account}
	where := "name IS NOT NULL"
	if id := c.Param("id"); id != "" {
		where = "name IS NULL AND dataset_id=?"
		args = append(args, id)
	}
	var rows []saved
	if failed(c, s.App.SelectContext(c, &rows, "SELECT id,dataset_id,name,query_text,query_text AS statement,row_count,elapsed_ms,created_at FROM queries WHERE tenant_id=? AND account_id=? AND "+where+" ORDER BY created_at DESC LIMIT 100", args...)) {
		return
	}
	result := []saved{}
	for _, r := range rows {
		if r.Dataset != nil {
			if _, ok := p.Scope(*r.Dataset); !ok {
				continue
			}
		}
		result = append(result, r)
	}
	c.JSON(200, result)
}

type sqlInput struct {
	Dataset string `json:"datasetId" binding:"required,uuid"`
	SQL     string `json:"sql" binding:"required,max=16000"`
}

func (s *Server) saveSQL(c *gin.Context) {
	var in struct {
		Dataset *string `json:"datasetId" binding:"omitempty,uuid"`
		SQL     string  `json:"sql" binding:"required,max=16000"`
		Name    string  `binding:"required,max=140"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Dataset != nil {
		if _, ok := s.getDataset(c, *in.Dataset); !ok {
			return
		}
	}
	p := principal(c)
	id := uuid.NewString()
	_, err := s.App.ExecContext(c, "INSERT INTO queries(id,tenant_id,account_id,dataset_id,name,query_text) VALUES(?,?,?,?,?,?)", id, p.Tenant, p.Account, in.Dataset, in.Name, in.SQL)
	if !failed(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}
func (s *Server) executeSQL(c *gin.Context) {
	var in sqlInput
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	engine := query.Engine{DB: s.DB}
	scope, err := engine.Scope(c, p, in.Dataset)
	if err != nil {
		fail(c, 403, "数据集不可用")
		return
	}
	t, err := engine.Execute(c, scope, in.SQL)
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	_, err = s.App.ExecContext(c, "INSERT INTO queries(id,tenant_id,account_id,dataset_id,query_text,row_count,elapsed_ms) VALUES(?,?,?,?,?,?,?)", uuid.NewString(), p.Tenant, p.Account, in.Dataset, in.SQL, len(t.Rows), t.Elapsed)
	if !failed(c, err) {
		c.JSON(200, t)
	}
}
