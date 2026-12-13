package server

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (s *Server) access(c *gin.Context) {
	p := principal(c)
	if c.Request.Method == "GET" {
		rows := []json.RawMessage{}
		q := "SELECT JSON_OBJECT('id',id,'datasetId',dataset_id,'accountId',account_id,'stores',stores,'reason',reason,'status',status) FROM access_requests WHERE tenant_id=?"
		args := []any{p.Tenant}
		if p.Role != "admin" {
			q += " AND account_id=?"
			args = append(args, p.Account)
		}
		if failed(c, s.App.SelectContext(c, &rows, q, args...)) {
			return
		}
		datasets := []json.RawMessage{}
		if failed(c, s.App.SelectContext(c, &datasets, "SELECT JSON_OBJECT('id',id,'name',name) FROM datasets WHERE tenant_id=?", p.Tenant)) {
			return
		}
		c.JSON(200, gin.H{"requests": rows, "datasets": datasets})
		return
	}
	if id := c.Param("id"); id != "" {
		var in struct {
			Approve *bool `binding:"required"`
		}
		if !bind(c, &in) {
			return
		}
		var req struct {
			Account, Dataset string
			Stores           []byte
		}
		if failed(c, s.App.GetContext(c, &req, "SELECT account_id account,dataset_id dataset,stores FROM access_requests WHERE id=? AND tenant_id=? AND status='pending'", id, p.Tenant)) {
			return
		}
		state := "returned"
		tx, err := s.App.BeginTxx(c, nil)
		if failed(c, err) {
			return
		}
		defer tx.Rollback()
		if *in.Approve {
			state = "approved"
			_, err = tx.ExecContext(c, "UPDATE memberships SET permissions=JSON_SET(permissions,?,CAST(? AS JSON)) WHERE tenant_id=? AND account_id=?", "$.\""+req.Dataset+"\"", req.Stores, p.Tenant, req.Account)
			if failed(c, err) {
				return
			}
		}
		res, err := tx.ExecContext(c, "UPDATE access_requests SET status=?,reviewer=? WHERE id=? AND status='pending'", state, p.Account, id)
		if failed(c, err) {
			return
		}
		n, err := res.RowsAffected()
		if failed(c, err) {
			return
		}
		if n == 0 {
			fail(c, 409, "已审核")
			return
		}
		if !failed(c, tx.Commit()) {
			c.Status(204)
		}
		return
	}
	var in struct {
		DatasetID string   `binding:"uuid"`
		Stores    []string `binding:"required"`
		Reason    string   `binding:"required,max=1000"`
	}
	if !bind(c, &in) {
		return
	}
	b, err := json.Marshal(in.Stores)
	if failed(c, err) {
		return
	}
	id := uuid.NewString()
	res, err := s.App.ExecContext(c, "INSERT INTO access_requests(id,tenant_id,account_id,dataset_id,stores,reason) SELECT ?,tenant_id,?,id,?,? FROM datasets WHERE id=? AND tenant_id=?", id, p.Account, b, in.Reason, in.DatasetID, p.Tenant)
	if failed(c, err) {
		return
	}
	n, err := res.RowsAffected()
	if failed(c, err) {
		return
	}
	if n == 0 {
		fail(c, 404, "数据集不存在")
		return
	}
	c.JSON(201, gin.H{"id": id})
}
