package identity

import "encoding/json"

type MemberSummary struct {
	ID          string          `json:"id"`
	Username    string          `json:"username"`
	DisplayName string          `json:"display_name"`
	Role        string          `json:"role"`
	Grants      json.RawMessage `json:"grants"`
}

type UpsertMemberInput struct {
	Username    string              `json:"username"`
	DisplayName string              `json:"displayName"`
	Password    string              `json:"password"`
	Role        string              `json:"role" binding:"oneof=admin service analyst"`
	Grants      map[string][]string `json:"grants" binding:"required"`
}

type AuditRecord struct {
	ID        string `json:"id"`
	RunID     string `json:"run_id"`
	MetricID  string `json:"metric_id"`
	Decision  string `json:"decision"`
	Statement string `json:"statement"`
	RowCount  int    `json:"row_count"`
	ElapsedMS int    `json:"elapsed_ms"`
	CreatedAt string `json:"created_at"`
}

type AccessListResult struct {
	Requests []json.RawMessage `json:"requests"`
	Datasets []json.RawMessage `json:"datasets"`
}

type CreateAccessInput struct {
	DatasetID string   `json:"datasetId" binding:"uuid"`
	Stores    []string `json:"stores" binding:"required"`
	Reason    string   `json:"reason" binding:"required,max=1000"`
}

type AssignAssetInput struct {
	Asset     string `json:"asset"`
	Domain    string `json:"domain"`
	Process   string `json:"process"`
	DatasetID string `json:"datasetId"`
	Owner     string `json:"owner"`
}

type RecoverBatchInput struct {
	ID      string `json:"id"`
	Batch   string `json:"batch"`
	Reason  string `json:"reason"`
	Approve bool   `json:"approve"`
}
