package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/identity"
	"slices"
	"time"
)

type Record struct {
	ID        string          `json:"id"`
	DatasetID string          `db:"dataset_id" json:"dataset_id"`
	Scope     string          `db:"access_scope" json:"-"`
	Question  string          `json:"question"`
	Status    string          `json:"status"`
	Intent    *string         `json:"intent"`
	Events    json.RawMessage `json:"events"`
	Result    json.RawMessage `json:"result"`
	Evidence  json.RawMessage `json:"-"`
	Created   time.Time       `db:"created_at" json:"created_at"`
	Finished  *time.Time      `db:"finished_at" json:"finished_at"`
}

func (r *execution) previous(ctx context.Context) (Result, error) {
	var data []byte
	err := r.Engine.DB.App.GetContext(ctx, &data, "SELECT result FROM runs WHERE tenant_id=? AND conversation_id=? AND dataset_id=? AND access_scope=? AND status='succeeded' AND result->'$.payload' IS NOT NULL ORDER BY created_at DESC LIMIT 1", r.scope.Tenant, r.ConversationID, r.DatasetID, scopeKey(r.scope.Stores))
	if err == sql.ErrNoRows {
		return Result{Status: "clarification", Message: "没有可回看的查询结果"}, nil
	}
	if err != nil {
		return Result{}, err
	}
	var result Result
	err = json.Unmarshal(data, &result)
	r.event("history_reference", Data{"mode": "saved", "runId": result.ID})
	return result, err
}
func (rt *Runtime) Records(ctx context.Context, p identity.Principal, id, conversation string) ([]Record, error) {
	where, arg := "conversation_id=?", conversation
	if id != "" {
		where, arg = "id=?", id
	}
	args := []any{p.Tenant, p.Account}
	if arg == "" {
		where = "TRUE"
	} else {
		args = append(args, arg)
	}
	var rows []Record
	err := rt.Engine.DB.App.SelectContext(ctx, &rows, "SELECT id,dataset_id,access_scope,question,status,intent,events,COALESCE(result,'null') AS result,COALESCE(evidence,JSON_ARRAY()) AS evidence,created_at,finished_at FROM runs WHERE tenant_id=? AND account_id=? AND "+where+" ORDER BY created_at DESC LIMIT 100", args...)
	if err != nil {
		return nil, err
	}
	out := []Record{}
	for _, row := range rows {
		stores, ok := p.Scope(row.DatasetID)
		if ok && scopeKey(stores) == row.Scope {
			out = append(out, row)
		}
	}
	return out, nil
}
func (r *execution) begin(ctx context.Context, p identity.Principal) error {
	db := r.Engine.DB.App
	key := scopeKey(r.scope.Stores)
	if r.ConversationID != "" && r.profile != "memory_disabled" {
		err := db.SelectContext(ctx, &r.history, `SELECT question,result->>'$.message' AS message,COALESCE(result->>'$.sql','') AS `+"`sql`"+` FROM runs WHERE tenant_id=? AND account_id=? AND conversation_id=? AND dataset_id=? AND access_scope=? AND status='succeeded' ORDER BY created_at DESC LIMIT 6`, p.Tenant, p.Account, r.ConversationID, r.DatasetID, key)
		if err != nil {
			return err
		}
		slices.Reverse(r.history)
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if r.ConversationID != "" {
		res, err := tx.ExecContext(ctx, "UPDATE conversations SET active_run=?,title=IF(title='新会话',LEFT(?,50),title) WHERE id=? AND account_id=? AND tenant_id=? AND active_run IS NULL", r.id, r.Question, r.ConversationID, p.Account, p.Tenant)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return sql.ErrNoRows
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO runs(id,tenant_id,account_id,conversation_id,dataset_id,batch_id,access_scope,question,status,events) VALUES(?,?,?,NULLIF(?,''),?,?,?,?,'running',JSON_ARRAY())", r.id, p.Tenant, p.Account, r.ConversationID, r.DatasetID, r.scope.Batch, key, r.Question)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *execution) finish(ctx context.Context, result Result) error {
	events, err := json.Marshal(r.events)
	if err != nil {
		return err
	}
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}
	evidence, err := json.Marshal(r.evidence)
	if err != nil {
		return err
	}
	tx, err := r.Engine.DB.App.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "UPDATE runs SET events=?,result=?,evidence=?,intent=?,status=?,finished_at=UTC_TIMESTAMP(6) WHERE id=?", events, body, evidence, r.route, result.Status, r.id)
	if err != nil {
		return err
	}
	if r.ConversationID != "" {
		if _, err = tx.ExecContext(ctx, "UPDATE conversations SET active_run=NULL WHERE id=? AND active_run=?", r.ConversationID, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
