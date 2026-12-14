package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"golang.org/x/crypto/bcrypt"
)

const importTaskName = "dataset-import"

type Service struct {
	store    *Store
	engine   query.Engine
	cfg      config.Config
	redisOpt asynq.RedisClientOpt
}

func NewService(store *Store, engine query.Engine, cfg config.Config, redisOpt asynq.RedisClientOpt) *Service {
	return &Service{store: store, engine: engine, cfg: cfg, redisOpt: redisOpt}
}

func digestToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Bootstrap 仅在首次启动时创建初始管理员与工作区，已有账号保持不变。
func (s *Service) Bootstrap(ctx context.Context) error {
	if s.cfg.Admin.Username == "" || s.cfg.Admin.Password == "" {
		return nil
	}
	username := strings.ToLower(s.cfg.Admin.Username)
	_, err := s.store.FindAccountIDByUsername(ctx, username)
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(s.cfg.Admin.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.store.CreateBootstrapAdmin(ctx, uuid.NewString(), uuid.NewString(), username, s.cfg.Admin.Name, s.cfg.Admin.Tenant, hash)
}

func (s *Service) Login(ctx context.Context, clientIP, username, password string) (string, authctx.Profile, error) {
	// 按分钟限制同一客户端的登录频次。
	if err := s.checkLoginRate(ctx, clientIP); err != nil {
		return "", authctx.Profile{}, err
	}
	account, err := s.store.FindEnabledAccount(ctx, strings.TrimSpace(username))
	if errors.Is(err, sql.ErrNoRows) {
		return "", authctx.Profile{}, httputil.NewError(401, "账号或密码错误")
	}
	if err != nil {
		return "", authctx.Profile{}, err
	}
	if bcrypt.CompareHashAndPassword(account.Hash, []byte(password)) != nil {
		return "", authctx.Profile{}, httputil.NewError(401, "账号或密码错误")
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err = s.store.CreateSession(ctx, digestToken(token), account.ID); err != nil {
		return "", authctx.Profile{}, err
	}
	profile, err := s.ProfileBySession(ctx, token)
	return token, profile, err
}

func (s *Service) checkLoginRate(ctx context.Context, clientIP string) error {
	key := "login:" + clientIP + ":" + time.Now().UTC().Format("200601021504")
	n, err := s.store.IncrLoginAttempt(ctx, key)
	if err != nil {
		return err
	}
	if n > 20 {
		return httputil.NewError(429, "登录请求过于频繁")
	}
	return nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, digestToken(token))
}

func (s *Service) ProfileBySession(ctx context.Context, token string) (authctx.Profile, error) {
	return s.store.ProfileBySessionDigest(ctx, digestToken(token))
}

func (s *Service) ProfileByServiceToken(ctx context.Context, tenant, token string) (authctx.Profile, error) {
	return s.store.ProfileByServiceDigest(ctx, tenant, digestToken(token))
}

func (s *Service) ListMembers(ctx context.Context, p authctx.Principal) ([]MemberSummary, error) {
	return s.store.ListMembers(ctx, p.Tenant)
}

func (s *Service) MutateMember(ctx context.Context, p authctx.Principal, method, targetID string, in UpsertMemberInput) (string, error) {
	if targetID == p.Account {
		return "", httputil.NewError(400, "请由其他管理员修改本人权限")
	}
	// 校验授权列表中的数据集全部归属当前租户且操作者具备权限。
	if method != "DELETE" {
		if err := s.verifyGrantedDatasets(ctx, p, in.Grants); err != nil {
			return "", err
		}
	}
	rawGrants, err := json.Marshal(in.Grants)
	if err != nil {
		return "", err
	}
	var passwordHash []byte
	id := targetID
	if id == "" {
		// 新增成员时查询既有账号或为新账号生成密码哈希。
		id, in.Username, passwordHash, err = s.resolveNewMemberAccount(ctx, in)
		if err != nil {
			return "", err
		}
	}
	if err = s.store.MutateMember(ctx, method, p.Tenant, id, in.Username, in.DisplayName, passwordHash, in.Role, rawGrants); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) verifyGrantedDatasets(ctx context.Context, p authctx.Principal, grants map[string][]string) error {
	for datasetID := range grants {
		if _, ok := p.Scope(datasetID); !ok {
			return httputil.NewError(403, "没有数据集权限")
		}
		exists, err := s.store.DatasetExists(ctx, p.Tenant, datasetID)
		if err != nil {
			return err
		}
		if !exists {
			return sql.ErrNoRows
		}
	}
	return nil
}

func (s *Service) resolveNewMemberAccount(ctx context.Context, in UpsertMemberInput) (id, username string, hash []byte, err error) {
	username = strings.ToLower(strings.TrimSpace(in.Username))
	if username == "" || in.DisplayName == "" {
		return "", "", nil, httputil.NewError(400, "请填写账号和姓名")
	}
	id, err = s.store.FindAccountIDByUsername(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		if len(in.Password) < 8 {
			return "", "", nil, httputil.NewError(400, "新账号密码至少需要八个字符")
		}
		hash, err = bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return "", "", nil, err
		}
		return uuid.NewString(), username, hash, nil
	}
	return id, username, nil, err
}

func (s *Service) IssueServiceToken(ctx context.Context, p authctx.Principal, memberID string) (string, error) {
	token := rand.Text()
	n, err := s.store.IssueServiceToken(ctx, p.Tenant, memberID, digestToken(token))
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", httputil.NewError(400, "请选择服务成员")
	}
	return token, nil
}

func (s *Service) ListAudit(ctx context.Context, p authctx.Principal) ([]AuditRecord, error) {
	records, err := s.store.ListAuditRuns(ctx, p.Tenant)
	if err != nil {
		return nil, err
	}
	out := make([]AuditRecord, 0)
	for _, r := range records {
		var steps []struct {
			ID, Statement string
			Count         int `json:"row_count"`
			Elapsed       int `json:"elapsed_ms"`
		}
		if len(r.Evidence) > 0 {
			if err = json.Unmarshal(r.Evidence, &steps); err != nil {
				return nil, err
			}
		}
		for _, step := range steps {
			out = append(out, AuditRecord{
				ID:        step.ID,
				RunID:     r.ID,
				MetricID:  r.Dataset,
				Decision:  r.Status,
				Statement: step.Statement,
				RowCount:  step.Count,
				ElapsedMS: step.Elapsed,
				CreatedAt: r.Created,
			})
		}
	}
	return out, nil
}

func (s *Service) ListAccessRequests(ctx context.Context, p authctx.Principal) (AccessListResult, error) {
	return s.store.ListAccessRequests(ctx, p)
}

func (s *Service) CreateAccessRequest(ctx context.Context, p authctx.Principal, in CreateAccessInput) (string, error) {
	stores, err := json.Marshal(in.Stores)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	n, err := s.store.CreateAccessRequest(ctx, id, p.Tenant, p.Account, in.DatasetID, stores, in.Reason)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", httputil.NewError(404, "数据集不存在")
	}
	return id, nil
}

func (s *Service) ReviewAccessRequest(ctx context.Context, p authctx.Principal, requestID string, approve bool) error {
	n, err := s.store.ReviewAccessRequest(ctx, p.Tenant, p.Account, requestID, approve)
	if err != nil {
		return err
	}
	if n == 0 {
		return httputil.NewError(409, "已审核")
	}
	return nil
}

func (s *Service) GovernanceOverview(ctx context.Context, p authctx.Principal, datasetID string) (map[string]any, error) {
	if _, ok := p.Scope(datasetID); !ok {
		return nil, httputil.NewError(403, "没有数据集权限")
	}
	exists, err := s.store.DatasetExists(ctx, p.Tenant, datasetID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, sql.ErrNoRows
	}
	tasks, requests, runs, ratings, checks, err := s.store.GovernanceSnapshot(ctx, p.Tenant, datasetID)
	if err != nil {
		return nil, err
	}
	scope, err := s.engine.Scope(ctx, p, datasetID)
	if err != nil {
		return nil, err
	}
	// 计算各资产当前字段与登记基线的字段漂移情况。
	inventory, err := s.buildGovernanceInventory(ctx, p.Tenant, scope)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"tasks":     tasks,
		"requests":  requests,
		"runs":      runs,
		"feedback":  ratings,
		"inventory": inventory,
	}
	if checks != nil {
		out["checks"] = checks
	}
	return out, nil
}

func (s *Service) buildGovernanceInventory(ctx context.Context, tenant string, scope query.Scope) ([]map[string]any, error) {
	inventory := []map[string]any{}
	for _, src := range query.Sources(scope) {
		item := map[string]any{"asset": src.Asset, "fields": src.Columns}
		domain, process, owner, rawFields, err := s.store.FindAssetAssignment(ctx, tenant, src.Asset)
		drift := []map[string]any{}
		if err == nil {
			item["assignment"] = map[string]any{"domain": domain, "process": process, "owner": owner}
			var before map[string]string
			if err = json.Unmarshal(rawFields, &before); err != nil {
				return nil, err
			}
			keys := map[string]bool{}
			for k := range before {
				keys[k] = true
			}
			for k := range src.Columns {
				keys[k] = true
			}
			for k := range keys {
				if before[k] != src.Columns[k] {
					affected := []string{}
					for _, m := range scope.Catalog {
						if strings.Contains(m.Formula, k) {
							affected = append(affected, m.Name)
						}
					}
					drift = append(drift, map[string]any{"field": k, "before": before[k], "after": src.Columns[k], "metrics": affected})
				}
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		item["drift"] = drift
		inventory = append(inventory, item)
	}
	return inventory, nil
}

func (s *Service) AssignAsset(ctx context.Context, p authctx.Principal, in AssignAssetInput) error {
	scope, err := s.engine.Scope(ctx, p, in.DatasetID)
	if err != nil {
		return err
	}
	owner, err := s.store.FindMemberInTenant(ctx, p.Tenant, in.Owner)
	if err != nil {
		return err
	}
	for _, src := range query.Sources(scope) {
		if src.Asset != in.Asset {
			continue
		}
		raw, err := json.Marshal(src.Columns)
		if err != nil {
			return err
		}
		return s.store.UpsertAssetAssignment(ctx, p.Tenant, in.Asset, in.Domain, in.Process, owner, raw)
	}
	return httputil.NewError(404, "未找到数据资产")
}

func (s *Service) RecoverBatch(ctx context.Context, p authctx.Principal, in RecoverBatchInput) error {
	if in.ID == "" {
		datasetID, err := s.store.FindFailedBatchDataset(ctx, in.Batch)
		if err != nil {
			return err
		}
		if err = s.ensureDatasetReadable(ctx, p, datasetID); err != nil {
			return err
		}
		return s.store.CreateRecoveryRequest(ctx, uuid.NewString(), datasetID, in.Batch, in.Reason)
	}
	datasetID, batchID, err := s.store.FindPendingRecovery(ctx, in.ID)
	if err != nil {
		return err
	}
	if err = s.ensureDatasetReadable(ctx, p, datasetID); err != nil {
		return err
	}
	state := "returned"
	var replacement *string
	if in.Approve {
		nextID := uuid.NewString()
		if err = os.Link(s.cfg.ImportFile(batchID), s.cfg.ImportFile(nextID)); err != nil {
			return err
		}
		replacement = &nextID
		state = "queued"
	}
	n, err := s.store.CompleteRecoveryReview(ctx, in.ID, state, replacement, p.Account, datasetID)
	if err != nil {
		return err
	}
	if n == 0 {
		return httputil.NewError(409, "该申请已处理")
	}
	if replacement != nil {
		client := asynq.NewClient(s.redisOpt)
		defer client.Close()
		_, err = client.Enqueue(asynq.NewTask(importTaskName, []byte(*replacement)), asynq.MaxRetry(0), asynq.Timeout(30*time.Minute))
		return err
	}
	return nil
}

func (s *Service) ensureDatasetReadable(ctx context.Context, p authctx.Principal, datasetID string) error {
	if _, ok := p.Scope(datasetID); !ok {
		return httputil.NewError(403, "没有数据集权限")
	}
	exists, err := s.store.DatasetExists(ctx, p.Tenant, datasetID)
	if err != nil {
		return err
	}
	if !exists {
		return sql.ErrNoRows
	}
	return nil
}
