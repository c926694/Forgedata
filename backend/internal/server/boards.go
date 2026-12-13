package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type card struct {
	ID         string  `json:"id"`
	Tenant     string  `json:"-" db:"tenant_id"`
	Account    string  `json:"-" db:"account_id"`
	Dataset    *string `json:"datasetId" db:"dataset_id"`
	Board      string  `json:"board" binding:"required,max=160"`
	Title      string  `json:"title" binding:"required,max=160"`
	Chart      string  `json:"chart" binding:"required"`
	Shared     bool    `json:"shared"`
	Owned      bool    `json:"owned"`
	Version    int     `json:"version"`
	Position   int64   `json:"position"`
	Statements []byte  `json:"-"`
	Campaign   *string `json:"campaign"`
	SQL        string  `json:"sql,omitempty"`
}

func (s *Server) boardRoutes(api *gin.RouterGroup) {
	api.GET("/cards", s.cards)
	api.POST("/sql/cards", s.saveCard)
	api.POST("/runs/:id/cards", s.saveCard)
	api.POST("/cards/:id/query", s.cards)
	api.POST("/boards/update", s.boardAction)
	api.POST("/cards/reorder", s.reorder)
	api.DELETE("/cards/:id", s.editCard)
	api.PUT("/cards/:id", s.editCard)
}
func (s *Server) saveCard(c *gin.Context) {
	var in card
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	statements := []string{}
	if id := c.Param("id"); id != "" {
		records, err := s.Agent.Records(c, p, id, "")
		if failed(c, err) {
			return
		}
		if len(records) == 0 {
			fail(c, 404, "找不到回答")
			return
		}
		in.Dataset = &records[0].DatasetID
		var evidence []agent.Evidence
		if failed(c, json.Unmarshal(records[0].Evidence, &evidence)) {
			return
		}
		for _, ev := range evidence {
			statements = append(statements, ev.SQL)
		}
		if len(statements) == 0 {
			var result agent.Result
			if failed(c, json.Unmarshal(records[0].Result, &result)) {
				return
			}
			if result.SQL != "" {
				statements = append(statements, result.SQL)
			}
		}
	} else if in.SQL != "" {
		statements = append(statements, in.SQL)
	}
	if in.Dataset == nil || len(statements) == 0 {
		fail(c, 400, "需要可刷新的查询结果")
		return
	}
	scope, err := s.Agent.Engine.Scope(c, p, *in.Dataset)
	if failed(c, err) {
		return
	}
	for _, stmt := range statements {
		if err = s.Agent.Engine.Check(c, scope, stmt); err != nil {
			fail(c, 400, err.Error())
			return
		}
	}
	raw, err := json.Marshal(statements)
	if failed(c, err) {
		return
	}
	id := uuid.NewString()
	_, err = s.App.ExecContext(c, "INSERT INTO cards(id,tenant_id,account_id,dataset_id,board,title,chart,shared,statements,version) VALUES(?,?,?,?,?,?,?,?,?,?)", id, p.Tenant, p.Account, *in.Dataset, in.Board, in.Title, in.Chart, in.Shared, raw, scope.Revision)
	if !failed(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}
func (s *Server) cards(c *gin.Context) {
	p := principal(c)
	rows := []card{}
	q := "SELECT * FROM cards WHERE tenant_id=? AND (account_id=? OR shared)"
	args := []any{p.Tenant, p.Account}
	id := c.Param("id")
	if id != "" {
		q += " AND id=?"
		args = append(args, id)
	}
	if failed(c, s.App.SelectContext(c, &rows, q+" ORDER BY position", args...)) {
		return
	}
	visible := rows[:0]
	for _, row := range rows {
		if row.Dataset != nil {
			if _, ok := p.Scope(*row.Dataset); !ok {
				continue
			}
		}
		row.Owned = row.Account == p.Account
		visible = append(visible, row)
	}
	if id == "" {
		c.JSON(200, visible)
		return
	}
	if len(visible) == 0 {
		fail(c, 404, "卡片不存在")
		return
	}
	row := visible[0]
	var in struct {
		From, To string
		Filter   query.Filter
	}
	if !bind(c, &in) {
		return
	}
	if row.Campaign != nil {
		s.campaignCard(c, *row.Campaign)
		return
	}
	scope, err := s.Agent.Engine.Scope(c, p, *row.Dataset)
	if failed(c, err) {
		return
	}
	scope.From, scope.To, scope.Filter = in.From, in.To, in.Filter
	var statements []string
	if failed(c, json.Unmarshal(row.Statements, &statements)) {
		return
	}
	tables := []query.Table{}
	for _, stmt := range statements {
		t, err := s.Agent.Engine.Execute(c, scope, stmt)
		if failed(c, err) {
			return
		}
		tables = append(tables, t)
	}
	if len(tables) == 1 {
		c.JSON(200, tables[0])
		return
	}
	c.JSON(200, gin.H{"kind": "query_tables", "tables": tables})
}
func (s *Server) editCard(c *gin.Context) {
	p := principal(c)
	id := c.Param("id")
	where := " WHERE tenant_id=? AND account_id=? AND id=?"
	var err error
	if c.Request.Method == "DELETE" {
		_, err = s.App.ExecContext(c, "DELETE FROM cards"+where, p.Tenant, p.Account, id)
	} else {
		var in card
		if !bind(c, &in) {
			return
		}
		_, err = s.App.ExecContext(c, "UPDATE cards SET title=?,board=?,shared=?,chart=?,position=?"+where, in.Title, in.Board, in.Shared, in.Chart, in.Position, p.Tenant, p.Account, id)
	}
	if !failed(c, err) {
		c.Status(204)
	}
}
func (s *Server) boardAction(c *gin.Context) {
	var in struct {
		Board  string `binding:"required"`
		Action string `binding:"oneof=delete share private"`
	}
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	q := map[string]string{"delete": "DELETE FROM cards", "share": "UPDATE cards SET shared=TRUE", "private": "UPDATE cards SET shared=FALSE"}[in.Action]
	_, err := s.App.ExecContext(c, q+" WHERE tenant_id=? AND account_id=? AND board=?", p.Tenant, p.Account, in.Board)
	if !failed(c, err) {
		c.Status(204)
	}
}
func (s *Server) reorder(c *gin.Context) {
	var in struct{ ID, Target string }
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	var rows []card
	if failed(c, s.App.SelectContext(c, &rows, "SELECT id,position,board FROM cards WHERE tenant_id=? AND account_id=? AND id IN (?,?)", p.Tenant, p.Account, in.ID, in.Target)) {
		return
	}
	if len(rows) != 2 || rows[0].Board != rows[1].Board {
		fail(c, 400, "请选择同一看板的两张卡片")
		return
	}
	tx, err := s.App.BeginTxx(c, nil)
	if failed(c, err) {
		return
	}
	defer tx.Rollback()
	for _, v := range []struct {
		ID       string
		Position int64
	}{{rows[0].ID, -rows[0].Position}, {rows[1].ID, rows[0].Position}, {rows[0].ID, rows[1].Position}} {
		_, err = tx.ExecContext(c, "UPDATE cards SET position=? WHERE id=?", v.Position, v.ID)
		if failed(c, err) {
			return
		}
	}
	if !failed(c, tx.Commit()) {
		c.Status(204)
	}
}
