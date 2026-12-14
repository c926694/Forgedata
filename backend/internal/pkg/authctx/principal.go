package authctx

import (
	"database/sql"
	"encoding/json"
)

type Principal struct {
	Account     string
	Tenant      string
	Role        string
	Permissions map[string][]string
}

func (p Principal) Scope(datasetID string) ([]string, bool) {
	stores, ok := p.Permissions[datasetID]
	return stores, ok || p.Role == "admin"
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

func (p Profile) Authorize(tenant string) (Principal, error) {
	for _, m := range p.Memberships {
		if m.Tenant == tenant {
			a := Principal{Account: p.Account.ID, Tenant: tenant, Role: m.Role}
			return a, json.Unmarshal(m.Permissions, &a.Permissions)
		}
	}
	return Principal{}, sql.ErrNoRows
}
