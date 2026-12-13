package server

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
	"strings"
)

func (s *Server) accessRoutes(api *gin.RouterGroup) {
	g := api.Group("/admin/members", admin)
	g.GET("", s.members)
	g.POST("", s.member)
	g.PATCH("/:id", s.member)
	g.DELETE("/:id", s.member)
	g.POST("/:id/token", s.issueToken)
	api.GET("/admin/audit", admin, s.audit)
 g2:=api.Group("/admin/governance",admin)
 g2.GET("/:id",s.governance)
 g2.POST("/assign",s.assign)
 g2.POST("/request",s.recoverBatch)
 g2.POST("/review",s.recoverBatch)
	api.GET("/access", s.access)
	api.POST("/access", s.access)
	api.POST("/access/:id", admin, s.access)
}
func (s *Server) members(c *gin.Context) {
	var rows []struct {
		ID, Role string
		Grants   json.RawMessage `db:"grants_json"`
	}
	if failed(c, s.App.SelectContext(c, &rows, "SELECT account_id id,role,permissions AS grants_json FROM memberships WHERE tenant_id=?", principal(c).Tenant)) {
		return
	}
	ids := []string{}
	data := map[string]gin.H{}
	for _, row := range rows {
		ids = append(ids, row.ID)
		data[row.ID] = gin.H{"id": row.ID, "role": row.Role, "grants": row.Grants}
	}
	q, args, err := sqlx.In("SELECT id,username,display_name FROM accounts WHERE id IN (?) ORDER BY username", ids)
	var accounts []identity.Account
	if failed(c, err) || failed(c, s.App.SelectContext(c, &accounts, q, args...)) {
		return
	}
	out := []gin.H{}
	for _, a := range accounts {
		row := data[a.ID]
		row["username"] = a.Username
		row["display_name"] = a.Name
		out = append(out, row)
	}
	c.JSON(200, out)
}
func (s *Server) member(c *gin.Context) {
	p, id := principal(c), c.Param("id")
	if id == p.Account {
		fail(c, 400, "请由其他管理员修改本人权限")
		return
	}
	var in struct {
		Username, DisplayName, Password string
		Role                            string              `binding:"oneof=admin service analyst"`
		Grants                          map[string][]string `binding:"required"`
	}
	if c.Request.Method != "DELETE" && !bind(c, &in) {
		return
	}
	for ds := range in.Grants {
		if _, ok := s.getDataset(c, ds); !ok {
			return
		}
	}
	raw, err := json.Marshal(in.Grants)
	if failed(c, err) {
		return
	}
	var hash []byte
	if id == "" {
		in.Username = strings.ToLower(strings.TrimSpace(in.Username))
		if in.Username == "" || in.DisplayName == "" {
			fail(c, 400, "请填写账号和姓名")
			return
		}
		err = s.App.GetContext(c, &id, "SELECT id FROM accounts WHERE username=?", in.Username)
		if err == sql.ErrNoRows {
			if len(in.Password) < 8 {
				fail(c, 400, "新账号密码至少需要八个字符")
				return
			}
			hash, err = bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			id = uuid.NewString()
		}
		if failed(c, err) {
			return
		}
	}
	tx, err := s.App.BeginTxx(c, nil)
	if failed(c, err) {
		return
	}
	defer tx.Rollback()
	if hash != nil {
		_, err = tx.ExecContext(c, "INSERT INTO accounts(id,username,display_name,password_hash) VALUES(?,?,?,?)", id, in.Username, in.DisplayName, hash)
		if failed(c, err) {
			return
		}
	}
	switch c.Request.Method {
	case "DELETE":
		_, err = tx.ExecContext(c, "DELETE FROM memberships WHERE account_id=? AND tenant_id=?", id, p.Tenant)
	case "PATCH":
		_, err = tx.ExecContext(c, "UPDATE memberships SET role=?,permissions=? WHERE account_id=? AND tenant_id=?", in.Role, raw, id, p.Tenant)
	case "POST":
		_, err = tx.ExecContext(c, "INSERT INTO memberships(account_id,tenant_id,role,permissions) VALUES(?,?,?,?)", id, p.Tenant, in.Role, raw)
	}
	if failed(c, err) {
		return
	}
	_, err = tx.ExecContext(c, "DELETE FROM service_tokens WHERE account_id=? AND tenant_id=?", id, p.Tenant)
	if !failed(c, err) && !failed(c, tx.Commit()) {
		c.JSON(200, gin.H{"id": id})
	}
}
func (s *Server) issueToken(c *gin.Context) {
	token := rand.Text()
	digest := sha256.Sum256([]byte(token))
	tenant := principal(c).Tenant
	res, err := s.App.ExecContext(c, "INSERT INTO service_tokens(digest,tenant_id,account_id,expires_at) SELECT ?,tenant_id,account_id,UTC_TIMESTAMP()+INTERVAL 1 DAY FROM memberships WHERE tenant_id=? AND account_id=? AND role='service'", digest[:], tenant, c.Param("id"))
	if failed(c, err) {
		return
	}
	n, err := res.RowsAffected()
	if failed(c, err) {
		return
	}
	if n == 0 {
		fail(c, 400, "请选择服务成员")
		return
	}
	c.JSON(200, gin.H{"tenantId": tenant, "token": token})
}
func (s *Server) service(c *gin.Context, token string) {
	tenant := c.GetHeader("X-Tenant-ID")
	digest := sha256.Sum256([]byte(token))
	var m identity.Member
	var id string
	err := s.App.GetContext(c, &id, "SELECT account_id FROM service_tokens WHERE digest=? AND tenant_id=? AND expires_at>UTC_TIMESTAMP()", digest[:], tenant)
	if err == sql.ErrNoRows {
		fail(c, 401, "凭据无效")
		return
	}
	if failed(c, err) || failed(c, s.App.GetContext(c, &m, "SELECT tenant_id,role,permissions FROM memberships WHERE tenant_id=? AND account_id=? AND role='service'", tenant, id)) {
		return
	}
	c.Set("profile", identity.Profile{Account: identity.Account{ID: id}, Memberships: []identity.Member{m}})
}
func (s *Server) audit(c *gin.Context) {
	var records []struct {
		ID, Status, Dataset string
		Evidence            []byte
		Created             string
	}
	if failed(c, s.App.SelectContext(c, &records, "SELECT id,status,dataset_id dataset,evidence,CAST(created_at AS CHAR) created FROM runs WHERE tenant_id=? ORDER BY created_at DESC LIMIT 100", principal(c).Tenant)) {
		return
	}
	out := []gin.H{}
	for _, r := range records {
		var steps []struct {
			ID, Statement string
			Count         int `json:"row_count"`
			Elapsed       int `json:"elapsed_ms"`
		}
		if len(r.Evidence) > 0 && failed(c, json.Unmarshal(r.Evidence, &steps)) {
			return
		}
		for _, step := range steps {
			out = append(out, gin.H{"id": step.ID, "run_id": r.ID, "metric_id": r.Dataset, "decision": r.Status, "statement": step.Statement, "row_count": step.Count, "elapsed_ms": step.Elapsed, "created_at": r.Created})
		}
	}
	c.JSON(200, out)
}
