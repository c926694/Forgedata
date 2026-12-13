package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
	"reflect"
	"slices"
	"strings"
)

type catalogState struct {
	Revision          int    `json:"revision"`
	Draft             []byte `json:"-"`
	Published         []byte `json:"-"`
	PublishedRevision *int   `db:"published_revision" json:"-"`
}

func (s *Server) catalogRoutes(api *gin.RouterGroup) {
	g := api.Group("/admin/datasets/:id", admin)
	g.GET("/catalog-draft", s.editDraft)
	g.PUT("/metric", s.editDraft)
	g.PUT("/dimension", s.editDraft)
	g.PUT("/catalog-draft", s.editDraft)
	g.POST("/publish", s.editDraft)
	g.POST("/refresh-values", func(c *gin.Context) {
		scope, err := s.Agent.Engine.Scope(c, principal(c), c.Param("id"))
		if failed(c, err) {
			return
		}
		if !failed(c, retrieval.Values(c, s.Reader, scope.Batch)) {
			c.Status(204)
		}
	})
	for _, prefix := range []string{"/datasets/:id/catalog-proposals", "/admin/datasets/:id/catalog-proposals"} {
		group := api.Group(prefix)
		if prefix[1] == 'a' {
			group.Use(admin)
			group.POST("/:proposal/review", s.proposal)
		} else {
			group.POST("", s.proposal)
			group.POST("/:proposal/turn", s.proposal)
			group.POST("/:proposal/submit", s.proposal)
		}
		group.GET("", s.proposal)
		group.GET("/:proposal", s.proposal)
	}
}
func (s *Server) state(c *gin.Context, id string) (catalogState, bool) {
	var st catalogState
	d, err := query.DefaultDocument()
	if failed(c, err) {
		return st, false
	}
	data, err := json.Marshal(d)
	if failed(c, err) {
		return st, false
	}
	_, err = s.App.ExecContext(c, "INSERT INTO catalogs(dataset_id,draft) VALUES(?,?) ON DUPLICATE KEY UPDATE dataset_id=dataset_id", id, data)
	if failed(c, err) {
		return st, false
	}
	return st, !failed(c, s.App.GetContext(c, &st, "SELECT revision,draft,published,published_revision FROM catalogs WHERE dataset_id=?", id))
}
func (s *Server) validateCatalog(c *gin.Context, id string, doc query.Document) bool {
	metrics, err := doc.Active()
	if err != nil {
		fail(c, 400, err.Error())
		return false
	}
	for _, m := range metrics {
		if err = s.Agent.Engine.Check(c, query.Scope{Dataset: id}, "SELECT "+m.Formula+" AS metric_value FROM retail_lines"); err != nil {
			fail(c, 400, m.Name+"："+err.Error())
			return false
		}
	}
	return true
}
func editItem(c *gin.Context, doc *query.Document) (query.Entry, bool) {
	var in struct {
		ID          string `binding:"omitempty,max=64"`
		Field       string
		Name        string   `binding:"required,max=80"`
		Description string   `binding:"required,max=2000"`
		Aliases     []string `binding:"required,max=20,dive,required,max=120"`
		Enabled     *bool
		Formula     string
		Dimensions  []string
		Unit        string `binding:"max=24"`
	}
	if !bind(c, &in) {
		return nil, false
	}
	metric := strings.HasSuffix(c.FullPath(), "/metric")
	key, value, rows := "field", in.Field, &doc.Dimensions
	item := query.Entry{"name": in.Name, "description": in.Description, "aliases": in.Aliases, "enabled": in.Enabled == nil || *in.Enabled}
	if metric {
		if in.ID == "" || in.Formula == "" || len(in.Dimensions) == 0 {
			fail(c, 400, "请提供指标编号、公式和维度")
			return nil, false
		}
		key, value, rows = "id", in.ID, &doc.Metrics
		item["formula"] = in.Formula
		item["dimensions"] = in.Dimensions
		if in.Unit != "" {
			item["unit"] = in.Unit
		}
	} else if in.Enabled == nil || !slices.Contains(query.Dimensions, in.Field) {
		fail(c, 400, "请提供有效维度及启用状态")
		return nil, false
	}
	item[key] = value
	idx := slices.IndexFunc(*rows, func(v query.Entry) bool { return v[key] == value })
	if idx < 0 {
		*rows = append(*rows, item)
	} else {
		(*rows)[idx] = item
	}
	return item, true
}

// 指标版本只在该指标的定义变化时递增。
func versionMetrics(previous []byte, doc query.Document) error {
	var old, now query.Document
	if err := json.Unmarshal(previous, &old); err != nil {
		return err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &now); err != nil {
		return err
	}
	for i, m := range now.Metrics {
		version := 1
		for _, v := range old.Metrics {
			if v["id"] == m["id"] {
				if n, ok := v["version"].(float64); ok {
					version = int(n)
				}
				delete(m, "version")
				delete(v, "version")
				if !reflect.DeepEqual(m, v) {
					version++
				}
				break
			}
		}
		doc.Metrics[i]["version"] = version
	}
	return nil
}
func (s *Server) editDraft(c *gin.Context) {
	id := c.Param("id")
	d, ok := s.getDataset(c, id)
	if !ok {
		return
	}
	st, ok := s.state(c, id)
	if !ok {
		return
	}
	if c.Request.Method != "GET" {
		var in struct {
			Revision *int
			Yaml     string
		}
		var item query.Entry
		var draft query.Document
		single := strings.HasSuffix(c.FullPath(), "/metric") || strings.HasSuffix(c.FullPath(), "/dimension")
		if single {
			if failed(c, json.Unmarshal(st.Draft, &draft)) {
				return
			}
			var ok bool
			item, ok = editItem(c, &draft)
			if !ok {
				return
			}
		} else if c.Request.ContentLength != 0 || c.Request.Method == "PUT" {
			if !bind(c, &in) {
				return
			}
		}
		if in.Revision != nil && st.Revision != *in.Revision || !single && c.Request.Method == "PUT" && in.Revision == nil {
			fail(c, 409, "目录已更新")
			return
		}
		if c.Request.Method == "POST" {
			if d.Batch == nil {
				fail(c, 400, "请导入数据")
				return
			}
			var doc query.Document
			if failed(c, json.Unmarshal(st.Draft, &doc)) {
				return
			}
			metrics, err := doc.Active()
			if failed(c, err) {
				return
			}
			if failed(c, retrieval.Publish(c, retrieval.Collection(id, st.Revision), metrics, &doc)) {
				return
			}
			_, err = s.App.ExecContext(c, "UPDATE catalogs SET published=draft,published_revision=revision WHERE dataset_id=? AND revision=?", id, st.Revision)
			if !failed(c, err) {
				c.JSON(200, st)
			}
			return
		}
		if !single {
			if err := yaml.Unmarshal([]byte(in.Yaml), &draft); err != nil {
				fail(c, 400, err.Error())
				return
			}
		}
		doc := draft
		if failed(c, versionMetrics(st.Draft, doc)) {
			return
		}
		if !s.validateCatalog(c, id, doc) {
			return
		}
		data, err := json.Marshal(doc)
		if failed(c, err) {
			return
		}
		res, err := s.App.ExecContext(c, "UPDATE catalogs SET draft=?,revision=revision+1 WHERE dataset_id=? AND revision=?", data, id, st.Revision)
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
		if single {
			c.JSON(200, item)
			return
		}
		st.Draft = data
		st.Revision++
	}
	body, err := yaml.JSONToYAML(st.Draft)
	if failed(c, err) {
		return
	}
	out := gin.H{"catalog": json.RawMessage(st.Draft), "yaml": string(body), "revision": st.Revision, "published": nil}
	if st.Published != nil || d.Batch != nil {
		raw := st.Published
		if raw == nil {
			doc, err := query.DefaultDocument()
			if failed(c, err) {
				return
			}
			raw, err = json.Marshal(doc)
			if failed(c, err) {
				return
			}
		}
		pub, err := yaml.JSONToYAML(raw)
		if failed(c, err) {
			return
		}
		out["published"] = gin.H{"catalog": json.RawMessage(raw), "yaml": string(pub), "revision": st.PublishedRevision, "batchId": d.Batch}
	}
	c.JSON(200, out)
}
