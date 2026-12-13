package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
	"github.com/google/uuid"
	"reflect"
	"slices"
	"strings"
	"time"
)

type change struct {
	Key      string `json:"key"`
	Section  string `json:"section"`
	Target   string `json:"target"`
	Property string `json:"property"`
	Before   any    `json:"before"`
	Current  any    `json:"current"`
	After    any    `json:"after"`
	Conflict bool   `json:"conflict"`
}
type suggestion struct {
	ID            string            `json:"id"`
	Status        string            `json:"status"`
	Version       int               `json:"version"`
	Revision      int               `json:"revision"`
	Ready         bool              `json:"ready"`
	Original      string            `json:"originalYaml"`
	YAML          string            `json:"yaml"`
	Saved         string            `json:"savedYaml,omitempty"`
	SavedRevision int               `json:"savedRevision,omitempty"`
	Decisions     map[string]string `json:"decisions,omitempty"`
	Diff          []change          `json:"diff"`
	Messages      []gin.H           `json:"messages"`
}

func (v change) find(d query.Document) query.Entry {
	rows, key := d.Metrics, "id"
	switch v.Section {
	case "column":
		rows, key = d.Tables[0].Columns, "name"
	case "dimension":
		rows, key = d.Dimensions, "field"
	case "metric":
	default:
		return nil
	}
	for _, row := range rows {
		if row[key] == v.Target {
			return row
		}
	}
	return nil
}
func (v change) apply(d *query.Document) bool {
	item := v.find(*d)
	if v.Property == "create" && v.Section == "metric" {
		obj, ok := v.After.(map[string]any)
		if !ok || obj["id"] != v.Target || item != nil {
			return false
		}
		d.Metrics = append(d.Metrics, obj)
		return true
	}
	if item == nil || !slices.Contains([]string{"aliases", "description", "enabled", "name", "dimensions", "formula", "sync_values", "unit"}, v.Property) {
		return false
	}
	item[v.Property] = v.After
	return true
}
func (s *Server) proposal(c *gin.Context) {
	dataset, id := c.Param("id"), c.Param("proposal")
	if _, ok := s.getDataset(c, dataset); !ok {
		return
	}
	p := principal(c)
	review := strings.HasPrefix(c.FullPath(), "/api/admin/")
	where, args := "dataset_id=?", []any{dataset}
	if review {
		where += " AND status IN ('pending','accepted','returned')"
	} else {
		where += " AND account_id=?"
		args = append(args, p.Account)
	}
	if id == "" && c.Request.Method == "GET" {
		rows := []struct {
			ID      string    `json:"id"`
			Target  *string   `json:"target"`
			Author  string    `json:"author"`
			Status  string    `json:"status"`
			Updated time.Time `db:"updated_at" json:"updated_at"`
		}{}
		if !failed(c, s.App.SelectContext(c, &rows, "SELECT id,target,author,status,updated_at FROM proposals WHERE "+where+" ORDER BY updated_at DESC", args...)) {
			c.JSON(200, rows)
		}
		return
	}
	st, ok := s.state(c, dataset)
	if !ok {
		return
	}
	var doc query.Document
	if failed(c, json.Unmarshal(st.Draft, &doc)) {
		return
	}
	if id == "" {
		raw := st.Published
		if raw == nil {
			defaultDoc, err := query.DefaultDocument()
			if failed(c, err) {
				return
			}
			raw, err = json.Marshal(defaultDoc)
			if failed(c, err) {
				return
			}
		}
		y, err := yaml.JSONToYAML(raw)
		if failed(c, err) {
			return
		}
		row := suggestion{ID: uuid.NewString(), Version: 1, Status: "draft", Original: string(y), YAML: string(y), Diff: []change{}, Messages: []gin.H{}}
		data, err := json.Marshal(row)
		if failed(c, err) {
			return
		}
		_, err = s.App.ExecContext(c, "INSERT INTO proposals(id,dataset_id,account_id,author,detail) VALUES(?,?,?,?,?)", row.ID, dataset, p.Account, c.MustGet("profile").(identity.Profile).Account.Name, data)
		if !failed(c, err) {
			c.JSON(201, row)
		}
		return
	}
	var data []byte
	if failed(c, s.App.GetContext(c, &data, "SELECT detail FROM proposals WHERE "+where+" AND id=?", append(args, id)...)) {
		return
	}
	var row suggestion
	if failed(c, json.Unmarshal(data, &row)) {
		return
	}
	row.Revision = st.Revision
	for i, v := range row.Diff {
		current := v.find(doc)
		row.Diff[i].Current = current[v.Property]
		row.Diff[i].Conflict = !reflect.DeepEqual(v.Before, current[v.Property]) || v.Property == "create" && current != nil
	}
	if c.Request.Method == "GET" {
		c.JSON(200, row)
		return
	}
	var in struct {
		Version, Revision      int
		Text, Decision, Reason string
		Choices                map[string]string
	}
	if !bind(c, &in) {
		return
	}
	if row.Version != in.Version || review && row.Status != "pending" || !review && row.Status != "draft" && row.Status != "returned" {
		fail(c, 409, "建议状态已改变")
		return
	}
	turn := strings.HasSuffix(c.FullPath(), "/turn")
	save := false
	switch {
	case turn:
		var preview query.Document
		if failed(c, yaml.Unmarshal([]byte(row.YAML), &preview)) {
			return
		}
		row.Messages = append(row.Messages, gin.H{"role": "user", "content": in.Text})
		var answer struct {
			Message string
			Changes []change
		}
		if failed(c, s.Agent.EditCatalog(c.Request.Context(), gin.H{"catalog": preview, "messages": row.Messages, "request": in.Text}, &answer)) {
			return
		}
		for _, v := range answer.Changes {
			v.Key = v.Section + "." + v.Target + "." + v.Property
			v.Before = v.find(preview)[v.Property]
			if !v.apply(&preview) {
				fail(c, 400, "建议中包含无效字段")
				return
			}
			i := slices.IndexFunc(row.Diff, func(d change) bool { return d.Key == v.Key })
			if i < 0 {
				row.Diff = append(row.Diff, v)
			} else {
				row.Diff[i].After = v.After
			}
		}
		if !s.validateCatalog(c, dataset, preview) {
			return
		}
		y, err := yaml.Marshal(preview)
		if failed(c, err) {
			return
		}
		row.YAML = string(y)
		row.Ready = len(row.Diff) > 0
		row.Status = "draft"
		row.Messages = append(row.Messages, gin.H{"role": "assistant", "content": answer.Message})
	case !review && row.Ready:
		row.Status = "pending"
	case review && in.Decision == "return":
		row.Status = "returned"
		row.Messages = append(row.Messages, gin.H{"role": "assistant", "content": in.Reason})
	case review && in.Decision == "accept":
		if st.Revision != in.Revision {
			fail(c, 409, "草稿已更新")
			return
		}
		for _, v := range row.Diff {
			if v.Conflict && in.Choices[v.Key] == "keep" {
				continue
			}
			if v.Conflict && in.Choices[v.Key] != "apply" || !v.apply(&doc) {
				fail(c, 409, "请处理目录冲突")
				return
			}
		}
		if failed(c, versionMetrics(st.Draft, doc)) || !s.validateCatalog(c, dataset, doc) {
			return
		}
		y, err := yaml.Marshal(doc)
		if failed(c, err) {
			return
		}
		row.Saved = string(y)
		row.SavedRevision = st.Revision + 1
		row.Decisions = in.Choices
		row.Status = "accepted"
		save = true
	default:
		fail(c, 400, "无效审核操作")
		return
	}
	row.Version++
	data, err := json.Marshal(row)
	if failed(c, err) {
		return
	}
	tx, err := s.App.BeginTxx(c, nil)
	if failed(c, err) {
		return
	}
	defer tx.Rollback()
	if save {
		raw, err := json.Marshal(doc)
		if failed(c, err) {
			return
		}
		res, err := tx.ExecContext(c, "UPDATE catalogs SET draft=?,revision=revision+1 WHERE dataset_id=? AND revision=?", raw, dataset, st.Revision)
		if failed(c, err) {
			return
		}
		n, err := res.RowsAffected()
		if failed(c, err) {
			return
		}
		if n == 0 {
			fail(c, 409, "目录已更新")
			return
		}
	}
	target := "新建议"
	if len(row.Diff) > 0 {
		target = row.Diff[0].Target
	}
	res, err := tx.ExecContext(c, "UPDATE proposals SET version=?,status=?,target=?,detail=? WHERE id=? AND version=?", row.Version, row.Status, target, data, id, in.Version)
	if failed(c, err) {
		return
	}
	n, err := res.RowsAffected()
	if failed(c, err) {
		return
	}
	if n == 0 {
		fail(c, 409, "建议已更新")
		return
	}
	if failed(c, tx.Commit()) {
		return
	}
	if turn {
		c.SSEvent("done", row)
		return
	}
	c.JSON(200, row)
}
