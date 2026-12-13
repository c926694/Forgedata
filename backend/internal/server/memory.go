package server

import (
	"database/sql"
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
)

type feedback struct {
	Rating int    `json:"rating" binding:"oneof=-1 1"`
	Reason string `json:"reason" binding:"max=1000"`
}

func (s *Server) preferences(c *gin.Context) {
	p := principal(c)
	rows := []struct {
		Dataset string `db:"dataset_id" json:"dataset_id"`
		Name    string `json:"name"`
		Value   string `json:"value"`
	}{}
	if failed(c, s.App.SelectContext(c, &rows, "SELECT dataset_id,name,value FROM preferences WHERE tenant_id=? AND account_id=? ORDER BY updated_at DESC", p.Tenant, p.Account)) {
		return
	}
	visible := rows[:0]
	for _, row := range rows {
		if _, ok := p.Scope(row.Dataset); ok {
			visible = append(visible, row)
		}
	}
	c.JSON(200, visible)
}
func (s *Server) setPreference(c *gin.Context) {
	var in struct {
		Dataset string `json:"datasetId" binding:"required"`
		Name    string `json:"name" binding:"oneof=store country channel"`
		Value   string `json:"value" binding:"required,max=180"`
	}
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	scope, err := s.Agent.Engine.Scope(c, p, in.Dataset)
	if failed(c, err) {
		return
	}
	// 只接受当前授权门店实际存在的维度值。
	q := "SELECT 1 FROM retail_lines WHERE batch_id=? AND " + in.Name + "=?"
	args := []any{scope.Batch, in.Value}
	if len(scope.Stores) > 0 {
		q += " AND store IN (?)"
		args = append(args, scope.Stores)
	}
	q, args, err = sqlx.In(q+" LIMIT 1", args...)
	if failed(c, err) {
		return
	}
	var found int
	err = s.Reader.GetContext(c, &found, q, args...)
	if err == sql.ErrNoRows {
		fail(c, 400, "取值不存在或没有访问权限")
		return
	}
	if failed(c, err) {
		return
	}
	_, err = s.App.ExecContext(c, "INSERT INTO preferences(tenant_id,account_id,dataset_id,name,value) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE value=?,updated_at=NOW(6)", p.Tenant, p.Account, in.Dataset, in.Name, in.Value, in.Value)
	if !failed(c, err) {
		c.JSON(200, in)
	}
}
func (s *Server) deletePreference(c *gin.Context) {
	p := principal(c)
	_, err := s.App.ExecContext(c, "DELETE FROM preferences WHERE tenant_id=? AND account_id=? AND dataset_id=? AND name=?", p.Tenant, p.Account, c.Param("dataset"), c.Param("name"))
	if !failed(c, err) {
		c.Status(204)
	}
}
