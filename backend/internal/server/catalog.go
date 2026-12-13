package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/c926694/Forgedata/backend/internal/retrieval"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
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
			Revision int
			Yaml     string
		}
		if !bind(c, &in) {
			return
		}
		if st.Revision != in.Revision {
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
			_, err = s.App.ExecContext(c, "UPDATE catalogs SET published=draft,published_revision=revision WHERE dataset_id=? AND revision=?", id, in.Revision)
			if !failed(c, err) {
				c.JSON(200, st)
			}
			return
		}
		var doc query.Document
		if err := yaml.Unmarshal([]byte(in.Yaml), &doc); err != nil {
			fail(c, 400, err.Error())
			return
		}
		if !s.validateCatalog(c, id, doc) {
			return
		}
		data, err := json.Marshal(doc)
		if failed(c, err) {
			return
		}
		res, err := s.App.ExecContext(c, "UPDATE catalogs SET draft=?,revision=revision+1 WHERE dataset_id=? AND revision=?", data, id, in.Revision)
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
