package history

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

type Scope struct {
	Tenant          string
	Account         string
	ConversationID  string
	DatasetID       string
	AccessScopeKey  string
	Profile         string
	EvaluationBatch string
}

// LatestRaw 读取当前会话下最近一次成功运行的结果 JSON。
func LatestRaw(ctx context.Context, db *sqlx.DB, sc Scope) ([]byte, error) {
	if sc.Profile == "memory_disabled" {
		return nil, sql.ErrNoRows
	}
	var raw []byte
	err := db.GetContext(ctx, &raw, "SELECT result FROM runs WHERE tenant_id=? AND account_id=? AND conversation_id=? AND dataset_id=? AND access_scope=? AND status='succeeded' AND intent IN ('query','analysis','history','rerun_history') AND result->'$.payload' IS NOT NULL ORDER BY created_at DESC LIMIT 1", sc.Tenant, sc.Account, sc.ConversationID, sc.DatasetID, sc.AccessScopeKey)
	return raw, err
}
