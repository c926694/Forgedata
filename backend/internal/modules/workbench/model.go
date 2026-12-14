package workbench

import (
	"time"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
)

type SavedQuery struct {
	ID      string    `json:"id"`
	Dataset *string   `db:"dataset_id" json:"dataset_id"`
	Name    *string   `json:"name"`
	Text    string    `db:"query_text" json:"query_text"`
	SQL     string    `db:"statement" json:"sql"`
	Count   *int      `db:"row_count" json:"row_count"`
	Elapsed *int      `db:"elapsed_ms" json:"elapsed_ms"`
	Created time.Time `db:"created_at" json:"created_at"`
}

type SaveScriptInput struct {
	Dataset *string `json:"datasetId" binding:"omitempty,uuid"`
	SQL     string  `json:"sql" binding:"required,max=16000"`
	Name    string  `json:"name" binding:"required,max=140"`
}

type ExecuteSQLInput struct {
	Dataset string `json:"datasetId" binding:"required,uuid"`
	SQL     string `json:"sql" binding:"required,max=16000"`
}

type Card struct {
	ID         string  `json:"id"`
	Tenant     string  `json:"-" db:"tenant_id"`
	Account    string  `json:"-" db:"account_id"`
	Dataset    *string `json:"datasetId" db:"dataset_id"`
	Board      string  `json:"board" binding:"required,max=160"`
	Title      string  `json:"title" binding:"required,max=160"`
	Chart      string  `json:"chart" binding:"required"`
	Shared     bool    `json:"shared"`
	Owned      bool    `json:"owned"`
	Version    int     `json:"version"`
	Position   int64   `json:"position"`
	Statements []byte  `json:"-"`
	Campaign   *string `json:"campaign"`
	SQL        string  `json:"sql,omitempty"`
}

type QueryCardInput struct {
	From   string       `json:"from"`
	To     string       `json:"to"`
	Filter query.Filter `json:"filter"`
}

type BoardActionInput struct {
	Board  string `json:"board" binding:"required"`
	Action string `json:"action" binding:"oneof=delete share private"`
}

type ReorderCardsInput struct {
	ID     string `json:"id"`
	Target string `json:"target"`
}

type Campaign struct {
	ID            string           `json:"campaign"`
	First         string           `json:"first"`
	Last          string           `json:"last"`
	Units         int              `json:"units"`
	Matched       int              `json:"matched"`
	Orders        int              `json:"orders"`
	MatchedOrders int              `json:"matched_orders"`
	Revenue       float64          `json:"revenue"`
	Products      []map[string]any `json:"products,omitempty"`
	Audiences     []map[string]any `json:"audiences,omitempty"`
}

type AnalyzeCampaignInput struct {
	Current  string `json:"current"`
	Question string `json:"question" binding:"required,max=1000"`
	Previous string `json:"previous"`
}

type AnalyzeCampaignOutput struct {
	Campaign string `json:"campaign"`
	Reason   string `json:"reason"`
	Answer   string `json:"answer"`
}
