package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func sources(scope query.Scope) []gin.H {
	metrics := map[string][]any{"retail_lines": {}}
	for _, m := range scope.Catalog {
		metrics["retail_lines"] = append(metrics["retail_lines"], m)
	}
	for _, m := range scope.Candidates {
		k := m["source"].(string)
		metrics[k] = append(metrics[k], m)
	}
	rows := []gin.H{{"name": "retail_lines", "asset": "retail_lines", "domain": "零售", "process": "交易", "description": "零售交易明细", "columns": query.Columns, "metrics": metrics["retail_lines"]}}
	if len(scope.Stores) == 0 {
		for name, src := range query.Marketing {
			if metrics[name] == nil {
				metrics[name] = []any{}
			}
			rows = append(rows, gin.H{"name": name, "asset": "forgedata." + name, "domain": "营销", "process": "活动分析", "description": src.Description, "columns": src.Columns, "metrics": metrics[name]})
		}
	}
	for name, output := range scope.Outputs {
		cols := map[string]string{}
		for _, col := range output.Columns {
			cols[col.Key] = col.Type
		}
		if metrics[name] == nil {
			metrics[name] = []any{}
		}
		rows = append(rows, gin.H{"name": name, "asset": name, "domain": "数据开发", "process": "任务产出", "description": output.Description, "columns": cols, "metrics": metrics[name]})
	}
	return rows
}
func (s *Server) assets(c *gin.Context) {
	scope, err := s.Agent.Engine.Scope(c, principal(c), c.Param("id"))
	if failed(c, err) {
		return
	}
	names := []string{"retail_lines"}
	if len(scope.Stores) == 0 {
		for name := range query.Marketing {
			names = append(names, name)
		}
	}
	out := []gin.H{}
	for _, name := range names {
		var fields []json.RawMessage
		if failed(c, s.App.SelectContext(c, &fields, "SELECT JSON_OBJECT('attname',COLUMN_NAME,'description',COLUMN_COMMENT,'type',COLUMN_TYPE,'attnotnull',IF(IS_NULLABLE='NO',1,0)) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION", name)) {
			return
		}
		var size int64
		if failed(c, s.App.GetContext(c, &size, "SELECT DATA_LENGTH+INDEX_LENGTH FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", name)) {
			return
		}
		batch := scope.Batch
		if name != "retail_lines" {
			batch = "Complete Journey 2017"
		}
		out = append(out, gin.H{"name": name, "batch": batch, "owner": "forgedata", "bytes": size, "fields": fields, "partitions": []any{}})
	}
	for name, o := range scope.Outputs {
		cols := []gin.H{}
		for _, col := range o.Columns {
			cols = append(cols, gin.H{"attname": col.Key, "description": col.Label, "type": col.Type})
		}
		out = append(out, gin.H{"name": name, "batch": scope.Batch, "owner": o.Description, "bytes": len(o.Rows), "fields": cols, "partitions": []any{}})
	}
	c.JSON(200, out)
}
func (s *Server) submitMetric(c *gin.Context) {
	var in struct {
		DatasetID  string `binding:"required,uuid"`
		Name       string `binding:"required,max=160"`
		Unit       string `binding:"max=64"`
		Definition string
		SQL        string `binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	scope, err := s.Agent.Engine.Scope(c, principal(c), in.DatasetID)
	if failed(c, err) {
		return
	}
	if _, err = scope.Inspect(in.SQL); err != nil {
		fail(c, 400, err.Error())
		return
	}
	if err = s.Agent.Engine.Check(c, scope, in.SQL); err != nil {
		fail(c, 400, err.Error())
		return
	}
	id := uuid.NewString()
	_, err = s.App.ExecContext(c, "INSERT INTO candidates(id,dataset_id,name,source,unit,definition,sql_text) VALUES(?,?,?,?,?,?,?)", id, in.DatasetID, in.Name, scope.Source, in.Unit, in.Definition, in.SQL)
	if !failed(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}
func (s *Server) reviewMetric(c *gin.Context) {
	var in struct {
		ID    string `binding:"uuid"`
		State string `binding:"oneof=published disabled returned"`
	}
	if !bind(c, &in) {
		return
	}
	var ds string
	if failed(c, s.App.GetContext(c, &ds, "SELECT dataset_id FROM candidates WHERE id=?", in.ID)) {
		return
	}
	if _, ok := s.getDataset(c, ds); !ok {
		return
	}
	prior := "pending"
	if in.State == "disabled" {
		prior = "published"
	}
	res, err := s.App.ExecContext(c, "UPDATE candidates SET state=? WHERE id=? AND state=?", in.State, in.ID, prior)
	if failed(c, err) {
		return
	}
	n, err := res.RowsAffected()
	if failed(c, err) {
		return
	}
	if n == 0 {
		fail(c, 409, "审核状态已更新")
		return
	}
	c.JSON(200, in)
}
