package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
)

type Store struct {
	db    *sqlx.DB
	cache *redis.Client
}

func NewStore(db *sqlx.DB, cache *redis.Client) *Store {
	return &Store{db: db, cache: cache}
}

func (s *Store) IncrLoginAttempt(ctx context.Context, key string) (int64, error) {
	n, err := s.cache.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if n == 1 {
		s.cache.Expire(ctx, key, 2*time.Minute)
	}
	return n, nil
}

func (s *Store) FindAccountIDByUsername(ctx context.Context, username string) (string, error) {
	var id string
	err := s.db.GetContext(ctx, &id, "SELECT id FROM accounts WHERE username=?", username)
	return id, err
}

func (s *Store) CreateBootstrapAdmin(ctx context.Context, accountID, tenantID, username, displayName, tenantName string, passwordHash []byte) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO accounts(id,username,display_name,password_hash) VALUES(?,?,?,?)", accountID, username, displayName, passwordHash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO tenants VALUES(?,?)", tenantID, tenantName); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO memberships VALUES(?,?,'admin',JSON_OBJECT())", accountID, tenantID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) FindEnabledAccount(ctx context.Context, username string) (authctx.Account, error) {
	var account authctx.Account
	err := s.db.GetContext(ctx, &account, "SELECT id,password_hash FROM accounts WHERE username=? AND enabled", username)
	return account, err
}

func (s *Store) CreateSession(ctx context.Context, digest []byte, accountID string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 7 DAY)", digest, accountID)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, digest []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE digest=?", digest)
	return err
}

func (s *Store) ProfileBySessionDigest(ctx context.Context, digest []byte) (authctx.Profile, error) {
	p := authctx.Profile{Memberships: []authctx.Member{}}
	var accountID string
	if err := s.db.GetContext(ctx, &accountID, "SELECT account_id FROM sessions WHERE digest=? AND expires_at>UTC_TIMESTAMP()", digest); err != nil {
		return p, err
	}
	if err := s.db.GetContext(ctx, &p.Account, "SELECT id,username,display_name FROM accounts WHERE id=? AND enabled", accountID); err != nil {
		return p, err
	}
	if err := s.db.SelectContext(ctx, &p.Memberships, "SELECT tenant_id,role,permissions FROM memberships WHERE account_id=?", accountID); err != nil {
		return p, err
	}
	if len(p.Memberships) == 0 {
		return p, nil
	}
	ids := make([]string, 0, len(p.Memberships))
	for _, m := range p.Memberships {
		ids = append(ids, m.Tenant)
	}
	q, args, err := sqlx.In("SELECT id,name FROM tenants WHERE id IN (?)", ids)
	if err != nil {
		return p, err
	}
	var tenants []struct{ ID, Name string }
	if err = s.db.SelectContext(ctx, &tenants, q, args...); err != nil {
		return p, err
	}
	names := make(map[string]string, len(tenants))
	for _, t := range tenants {
		names[t.ID] = t.Name
	}
	for i, m := range p.Memberships {
		p.Memberships[i].Name = names[m.Tenant]
	}
	return p, nil
}

func (s *Store) ProfileByServiceDigest(ctx context.Context, tenant string, digest []byte) (authctx.Profile, error) {
	var accountID string
	if err := s.db.GetContext(ctx, &accountID, "SELECT account_id FROM service_tokens WHERE digest=? AND tenant_id=? AND expires_at>UTC_TIMESTAMP()", digest, tenant); err != nil {
		return authctx.Profile{}, err
	}
	var m authctx.Member
	if err := s.db.GetContext(ctx, &m, "SELECT tenant_id,role,permissions FROM memberships WHERE tenant_id=? AND account_id=? AND role='service'", tenant, accountID); err != nil {
		return authctx.Profile{}, err
	}
	return authctx.Profile{
		Account:     authctx.Account{ID: accountID},
		Memberships: []authctx.Member{m},
	}, nil
}

func (s *Store) ListMembers(ctx context.Context, tenant string) ([]MemberSummary, error) {
	var rows []struct {
		ID, Role string
		Grants   json.RawMessage `db:"grants_json"`
	}
	if err := s.db.SelectContext(ctx, &rows, "SELECT account_id id,role,permissions AS grants_json FROM memberships WHERE tenant_id=?", tenant); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []MemberSummary{}, nil
	}
	ids := make([]string, 0, len(rows))
	byID := make(map[string]MemberSummary, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		byID[row.ID] = MemberSummary{ID: row.ID, Role: row.Role, Grants: row.Grants}
	}
	q, args, err := sqlx.In("SELECT id,username,display_name FROM accounts WHERE id IN (?) ORDER BY username", ids)
	if err != nil {
		return nil, err
	}
	var accounts []authctx.Account
	if err = s.db.SelectContext(ctx, &accounts, q, args...); err != nil {
		return nil, err
	}
	out := make([]MemberSummary, 0, len(accounts))
	for _, a := range accounts {
		item := byID[a.ID]
		item.Username = a.Username
		item.DisplayName = a.Name
		out = append(out, item)
	}
	return out, nil
}

func (s *Store) DatasetExists(ctx context.Context, tenant, datasetID string) (bool, error) {
	var id string
	err := s.db.GetContext(ctx, &id, "SELECT id FROM datasets WHERE tenant_id=? AND id=?", tenant, datasetID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) MutateMember(ctx context.Context, method, tenant, accountID, username, displayName string, passwordHash []byte, role string, grants []byte) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if passwordHash != nil {
		if _, err = tx.ExecContext(ctx, "INSERT INTO accounts(id,username,display_name,password_hash) VALUES(?,?,?,?)", accountID, username, displayName, passwordHash); err != nil {
			return err
		}
	}
	switch method {
	case "DELETE":
		_, err = tx.ExecContext(ctx, "DELETE FROM memberships WHERE account_id=? AND tenant_id=?", accountID, tenant)
	case "PATCH":
		_, err = tx.ExecContext(ctx, "UPDATE memberships SET role=?,permissions=? WHERE account_id=? AND tenant_id=?", role, grants, accountID, tenant)
	case "POST":
		_, err = tx.ExecContext(ctx, "INSERT INTO memberships(account_id,tenant_id,role,permissions) VALUES(?,?,?,?)", accountID, tenant, role, grants)
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM service_tokens WHERE account_id=? AND tenant_id=?", accountID, tenant); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) IssueServiceToken(ctx context.Context, tenant, accountID string, digest []byte) (int64, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO service_tokens(digest,tenant_id,account_id,expires_at) SELECT ?,tenant_id,account_id,UTC_TIMESTAMP()+INTERVAL 1 DAY FROM memberships WHERE tenant_id=? AND account_id=? AND role='service'", digest, tenant, accountID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ListAuditRuns(ctx context.Context, tenant string) ([]struct {
	ID, Status, Dataset string
	Evidence            []byte
	Created             string
}, error) {
	var records []struct {
		ID, Status, Dataset string
		Evidence            []byte
		Created             string
	}
	err := s.db.SelectContext(ctx, &records, "SELECT id,status,dataset_id dataset,evidence,CAST(created_at AS CHAR) created FROM runs WHERE tenant_id=? ORDER BY created_at DESC LIMIT 100", tenant)
	return records, err
}

func (s *Store) ListAccessRequests(ctx context.Context, p authctx.Principal) (AccessListResult, error) {
	rows := []json.RawMessage{}
	q := "SELECT JSON_OBJECT('id',id,'datasetId',dataset_id,'accountId',account_id,'stores',stores,'reason',reason,'status',status) FROM access_requests WHERE tenant_id=?"
	args := []any{p.Tenant}
	if p.Role != "admin" {
		q += " AND account_id=?"
		args = append(args, p.Account)
	}
	if err := s.db.SelectContext(ctx, &rows, q, args...); err != nil {
		return AccessListResult{}, err
	}
	datasets := []json.RawMessage{}
	if err := s.db.SelectContext(ctx, &datasets, "SELECT JSON_OBJECT('id',id,'name',name) FROM datasets WHERE tenant_id=?", p.Tenant); err != nil {
		return AccessListResult{}, err
	}
	return AccessListResult{Requests: rows, Datasets: datasets}, nil
}

func (s *Store) CreateAccessRequest(ctx context.Context, id, tenant, account, datasetID string, stores []byte, reason string) (int64, error) {
	res, err := s.db.ExecContext(ctx, "INSERT INTO access_requests(id,tenant_id,account_id,dataset_id,stores,reason) SELECT ?,tenant_id,?,id,?,? FROM datasets WHERE id=? AND tenant_id=?", id, account, stores, reason, datasetID, tenant)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ReviewAccessRequest(ctx context.Context, tenant, reviewer, requestID string, approve bool) (int64, error) {
	var req struct {
		Account, Dataset string
		Stores           []byte
	}
	if err := s.db.GetContext(ctx, &req, "SELECT account_id account,dataset_id dataset,stores FROM access_requests WHERE id=? AND tenant_id=? AND status='pending'", requestID, tenant); err != nil {
		return 0, err
	}
	state := "returned"
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if approve {
		state = "approved"
		if _, err = tx.ExecContext(ctx, "UPDATE memberships SET permissions=JSON_SET(permissions,?,CAST(? AS JSON)) WHERE tenant_id=? AND account_id=?", "$.\""+req.Dataset+"\"", req.Stores, tenant, req.Account); err != nil {
			return 0, err
		}
	}
	res, err := tx.ExecContext(ctx, "UPDATE access_requests SET status=?,reviewer=? WHERE id=? AND status='pending'", state, reviewer, requestID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return n, err
	}
	return n, tx.Commit()
}

func (s *Store) GovernanceSnapshot(ctx context.Context, tenant, datasetID string) (tasks, requests []json.RawMessage, runs, ratings, checks json.RawMessage, err error) {
	tasks, requests = []json.RawMessage{}, []json.RawMessage{}
	if err = s.db.SelectContext(ctx, &tasks, "SELECT JSON_OBJECT('id',id,'created_at',created_at,'row_count',row_count,'source_name',source_name,'status',status,'error',error) FROM batches WHERE dataset_id=? ORDER BY created_at DESC LIMIT 100", datasetID); err != nil {
		return
	}
	if err = s.db.SelectContext(ctx, &requests, "SELECT JSON_OBJECT('id',id,'batch_id',batch_id,'status',status,'reason',reason,'replacement',replacement) FROM recoveries WHERE dataset_id=?", datasetID); err != nil {
		return
	}
	if err = s.db.GetContext(ctx, &runs, "SELECT JSON_OBJECT('total',COUNT(*),'successes',COUNT(IF(status='succeeded',1,NULL))) FROM runs WHERE tenant_id=? AND dataset_id=?", tenant, datasetID); err != nil {
		return
	}
	var ids []string
	if err = s.db.SelectContext(ctx, &ids, "SELECT run_id FROM feedback"); err != nil {
		return
	}
	ratings = json.RawMessage(`{"total":0,"positive":0}`)
	if len(ids) > 0 {
		var q string
		var args []any
		q, args, err = sqlx.In("SELECT id FROM runs WHERE tenant_id=? AND id IN (?)", tenant, ids)
		if err != nil {
			return
		}
		if err = s.db.SelectContext(ctx, &ids, q, args...); err != nil {
			return
		}
		if len(ids) > 0 {
			q, args, err = sqlx.In("SELECT JSON_OBJECT('total',COUNT(*),'positive',COUNT(IF(rating=1,1,NULL))) FROM feedback WHERE run_id IN (?)", ids)
			if err != nil {
				return
			}
			if err = s.db.GetContext(ctx, &ratings, q, args...); err != nil {
				return
			}
		}
	}
	err = s.db.GetContext(ctx, &checks, "SELECT report->'$.profiles' FROM evaluations WHERE dataset_id=? AND status='completed' ORDER BY finished_at DESC LIMIT 1", datasetID)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
		checks = nil
	}
	return
}

func (s *Store) FindAssetAssignment(ctx context.Context, tenant, asset string) (domain, process, owner string, fields []byte, err error) {
	var record struct {
		Domain, Process, Owner string
		Fields                 []byte
	}
	err = s.db.GetContext(ctx, &record, "SELECT domain,process,owner,fields FROM assignments WHERE tenant_id=? AND asset=?", tenant, asset)
	return record.Domain, record.Process, record.Owner, record.Fields, err
}

func (s *Store) FindMemberInTenant(ctx context.Context, tenant, accountID string) (string, error) {
	var owner string
	err := s.db.GetContext(ctx, &owner, "SELECT account_id FROM memberships WHERE tenant_id=? AND account_id=?", tenant, accountID)
	return owner, err
}

func (s *Store) UpsertAssetAssignment(ctx context.Context, tenant, asset, domain, process, owner string, fields []byte) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO assignments(tenant_id,asset,domain,process,owner,fields) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE domain=?,process=?,owner=?,fields=?", tenant, asset, domain, process, owner, fields, domain, process, owner, fields)
	return err
}

func (s *Store) FindFailedBatchDataset(ctx context.Context, batchID string) (string, error) {
	var dataset string
	err := s.db.GetContext(ctx, &dataset, "SELECT dataset_id FROM batches WHERE id=? AND status='failed'", batchID)
	return dataset, err
}

func (s *Store) CreateRecoveryRequest(ctx context.Context, id, datasetID, batchID, reason string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO recoveries(id,dataset_id,batch_id,reason) VALUES(?,?,?,?)", id, datasetID, batchID, reason)
	return err
}

func (s *Store) FindPendingRecovery(ctx context.Context, recoveryID string) (datasetID, batchID string, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT dataset_id,batch_id FROM recoveries WHERE id=? AND status='pending'", recoveryID).Scan(&datasetID, &batchID)
	return
}

func (s *Store) CompleteRecoveryReview(ctx context.Context, recoveryID, state string, replacement *string, reviewer, datasetID string) (int64, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE recoveries SET status=?,replacement=?,reviewer=? WHERE id=? AND status='pending'", state, replacement, reviewer, recoveryID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return n, err
	}
	if replacement != nil {
		if _, err = tx.ExecContext(ctx, "INSERT INTO batches(id,dataset_id,status,source_name) VALUES(?,?,'queued','retail.csv')", *replacement, datasetID); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit()
}
