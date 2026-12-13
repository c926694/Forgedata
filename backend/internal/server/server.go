package server

import (
	"database/sql"
	"errors"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"github.com/c926694/Forgedata/backend/internal/platform"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Server struct {
	*platform.DB
	Auth  identity.Store
	Agent *agent.Runtime
}

func New(d *platform.DB, runtime *agent.Runtime) *Server {
	return &Server{d, identity.Store{DB: d.App}, runtime}
}

const cookie = "forgedata_go"

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"message": message})
}
func failed(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, 404, "记录不存在")
		return true
	}
	slog.Error("请求失败", "path", c.FullPath(), "error", err)
	fail(c, 500, "服务处理失败")
	return true
}
func bind(c *gin.Context, v any) bool {
	if c.ShouldBindJSON(v) != nil {
		fail(c, 400, "请求参数有误")
		return false
	}
	return true
}
func principal(c *gin.Context) identity.Principal { return c.MustGet("principal").(identity.Principal) }
func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.ContextWithFallback = true
	r.Use(gin.Recovery())
	r.SetTrustedProxies(nil)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))
	r.GET("/health", func(c *gin.Context) {
		if !failed(c, s.App.PingContext(c)) {
			c.JSON(200, gin.H{"status": "ok"})
		}
	})
	api := r.Group("/api", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		o := c.GetHeader("Origin")
		if c.Request.Method != "GET" && o != "" && o != "http://localhost:24100" && o != "http://127.0.0.1:24100" {
			fail(c, 403, "请求来源未获授权")
		}
	})
	api.POST("/login", s.login)
	api.POST("/logout", s.logout)
	api.Use(s.authenticate)
	api.GET("/profile", func(c *gin.Context) { c.JSON(200, c.MustGet("profile")) })
	api.Use(s.authorize)
	api.POST("/mcp", s.mcp)
	s.accessRoutes(api)
	s.boardRoutes(api)
	s.campaignRoutes(api)
	s.queryRoutes(api)
	s.agentRoutes(api)
	s.catalogRoutes(api)
	api.GET("/admin/evaluations", admin, s.evaluations)
	api.POST("/admin/evaluations", admin, s.evaluations)
	s.developmentRoutes(api)
	api.GET("/datasets", s.datasets)
	api.POST("/admin/datasets", admin, s.newDataset)
	api.GET("/admin/datasets/:id", admin, s.detail)
	api.POST("/admin/datasets/:id/import", admin, s.upload)
	api.GET("/conversations", s.conversations)
	api.POST("/conversations", s.create)
	api.PATCH("/conversations/:id", s.rename)
	return r
}
func (s *Server) login(c *gin.Context) {
	var in struct {
		Username string `binding:"required,max=100"`
		Password string `binding:"required,max=200"`
	}
	if !bind(c, &in) {
		return
	}
	key := "login:" + c.ClientIP() + ":" + time.Now().UTC().Format("200601021504")
	n, err := s.Cache.Incr(c, key).Result()
	if failed(c, err) {
		return
	}
	if n == 1 {
		s.Cache.Expire(c, key, 2*time.Minute)
	}
	if n > 20 {
		fail(c, 429, "登录请求过于频繁")
		return
	}
	token, err := s.Auth.Login(c, in.Username, in.Password)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, 401, "账号或密码错误")
		return
	}
	if failed(c, err) {
		return
	}
	p, err := s.Auth.Profile(c, token)
	if failed(c, err) {
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(cookie, token, 604800, "/", "", false, true)
	c.JSON(200, p)
}
func (s *Server) logout(c *gin.Context) {
	t, _ := c.Cookie(cookie)
	if failed(c, s.Auth.Logout(c, t)) {
		return
	}
	c.SetCookie(cookie, "", -1, "/", "", false, true)
	c.Status(204)
}
func (s *Server) authenticate(c *gin.Context) {
	if token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok && c.FullPath() == "/api/mcp" {
		s.service(c, token)
		return
	}
	t, err := c.Cookie(cookie)
	if err != nil {
		fail(c, 401, "请登录")
		return
	}
	p, err := s.Auth.Profile(c, t)
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, 401, "登录已过期")
		return
	}
	if !failed(c, err) {
		c.Set("profile", p)
	}
}
func (s *Server) authorize(c *gin.Context) {
	p, err := c.MustGet("profile").(identity.Profile).Authorize(c.GetHeader("X-Tenant-ID"))
	if errors.Is(err, sql.ErrNoRows) {
		fail(c, 403, "没有工作区权限")
		return
	}
	if !failed(c, err) {
		c.Set("principal", p)
	}
}
func (s *Server) conversations(c *gin.Context) {
	p := principal(c)
	rows := []struct {
		ID      string    `json:"id"`
		Title   string    `json:"title"`
		Active  *string   `db:"active_run" json:"active_run"`
		Updated time.Time `db:"updated_at" json:"updated_at"`
	}{}
	if !failed(c, s.App.SelectContext(c, &rows, "SELECT id,title,active_run,updated_at FROM conversations WHERE tenant_id=? AND account_id=? ORDER BY updated_at DESC LIMIT 100", p.Tenant, p.Account)) {
		c.JSON(200, rows)
	}
}
func (s *Server) create(c *gin.Context) {
	p := principal(c)
	id := uuid.NewString()
	_, err := s.App.ExecContext(c, "INSERT INTO conversations(id,tenant_id,account_id,title) VALUES(?,?,?,'新会话')", id, p.Tenant, p.Account)
	if !failed(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}
func (s *Server) rename(c *gin.Context) {
	var in struct {
		Title string `binding:"required,max=100"`
	}
	if !bind(c, &in) {
		return
	}
	p := principal(c)
	res, err := s.App.ExecContext(c, "UPDATE conversations SET title=? WHERE tenant_id=? AND account_id=? AND id=?", in.Title, p.Tenant, p.Account, c.Param("id"))
	if failed(c, err) {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(c, 404, "会话不存在")
		return
	}
	c.JSON(200, in)
}
