package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
	"strings"
)

type Principal struct {
	Account, Tenant, Role string
	Permissions           map[string][]string
}

func (p Principal) Scope(id string) ([]string, bool) {
	s, ok := p.Permissions[id]
	return s, ok || p.Role == "admin"
}

type Account struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `db:"display_name" json:"display_name"`
	Hash     []byte `db:"password_hash" json:"-"`
}
type Member struct {
	Tenant      string `db:"tenant_id" json:"tenant_id"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	Permissions []byte `json:"-"`
}
type Profile struct {
	Account     Account  `json:"account"`
	Memberships []Member `json:"memberships"`
}
type Store struct{ DB *sqlx.DB }

// 仅首次启动时创建管理员，已有账号的密码和授权保持不变。
func (s Store) Bootstrap(ctx context.Context) error {
	u := strings.ToLower(platform.Env("BOOTSTRAP_USERNAME"))
	var id string
	err := s.DB.GetContext(ctx, &id, "SELECT id FROM accounts WHERE username=?", u)
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(platform.Env("BOOTSTRAP_PASSWORD")), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id = uuid.NewString()
	tenant := uuid.NewString()
	if _, err = tx.ExecContext(ctx, "INSERT INTO accounts(id,username,display_name,password_hash) VALUES(?,?,?,?)", id, u, platform.Env("BOOTSTRAP_NAME"), hash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO tenants VALUES(?,?)", tenant, platform.Env("BOOTSTRAP_TENANT")); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO memberships VALUES(?,?,'admin',JSON_OBJECT())", id, tenant); err != nil {
		return err
	}
	return tx.Commit()
}
func digest(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }
func (s Store) Login(ctx context.Context, u, password string) (string, error) {
	var a Account
	err := s.DB.GetContext(ctx, &a, "SELECT id,password_hash FROM accounts WHERE username=? AND enabled", strings.TrimSpace(u))
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword(a.Hash, []byte(password)) != nil {
		return "", sql.ErrNoRows
	}
	b := make([]byte, 32)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	_, err = s.DB.ExecContext(ctx, "INSERT INTO sessions VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 7 DAY)", digest(token), a.ID)
	return token, err
}
func (s Store) Logout(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM sessions WHERE digest=?", digest(token))
	return err
}
func (s Store) Profile(ctx context.Context, token string) (Profile, error) {
	p := Profile{Memberships: []Member{}}
	var id string
	if err := s.DB.GetContext(ctx, &id, "SELECT account_id FROM sessions WHERE digest=? AND expires_at>UTC_TIMESTAMP()", digest(token)); err != nil {
		return p, err
	}
	if err := s.DB.GetContext(ctx, &p.Account, "SELECT id,username,display_name FROM accounts WHERE id=? AND enabled", id); err != nil {
		return p, err
	}
	if err := s.DB.SelectContext(ctx, &p.Memberships, "SELECT tenant_id,role,permissions FROM memberships WHERE account_id=?", id); err != nil {
		return p, err
	}
	if len(p.Memberships) == 0 {
		return p, nil
	}
	ids := []string{}
	for _, m := range p.Memberships {
		ids = append(ids, m.Tenant)
	}
	q, args, err := sqlx.In("SELECT id,name FROM tenants WHERE id IN (?)", ids)
	if err != nil {
		return p, err
	}
	var tenants []struct{ ID, Name string }
	if err = s.DB.SelectContext(ctx, &tenants, q, args...); err != nil {
		return p, err
	}
	names := map[string]string{}
	for _, t := range tenants {
		names[t.ID] = t.Name
	}
	for i, m := range p.Memberships {
		p.Memberships[i].Name = names[m.Tenant]
	}
	return p, nil
}
func (p Profile) Authorize(tenant string) (Principal, error) {
	for _, m := range p.Memberships {
		if m.Tenant == tenant {
			a := Principal{Account: p.Account.ID, Tenant: tenant, Role: m.Role}
			return a, json.Unmarshal(m.Permissions, &a.Permissions)
		}
	}
	return Principal{}, sql.ErrNoRows
}
