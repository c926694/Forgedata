package workspace

import (
	"time"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/agent/eval"
)

type Conversation struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Active  *string   `db:"active_run" json:"active_run"`
	Updated time.Time `db:"updated_at" json:"updated_at"`
}

type Preference struct {
	Dataset string `db:"dataset_id" json:"dataset_id"`
	Name    string `json:"name"`
	Value   string `json:"value"`
}

type SetPreferenceInput struct {
	Dataset string `json:"datasetId" binding:"required"`
	Name    string `json:"name" binding:"oneof=store country channel"`
	Value   string `json:"value" binding:"required,max=180"`
}

type Feedback struct {
	Rating int    `json:"rating" binding:"oneof=-1 1"`
	Reason string `json:"reason" binding:"max=1000"`
}

type SuggestSQLInput struct {
	DatasetID  string        `json:"datasetId" binding:"omitempty,uuid"`
	Columns    []string      `json:"columns" binding:"required_without=DatasetID,max=40,dive,required,max=160"`
	Question   string        `json:"question" binding:"required,max=1000"`
	InitialSQL string        `json:"initialSql" binding:"max=16000"`
	Editor     *agent.Editor `json:"editor"`
}

type EvaluationInput struct {
	Name      string      `json:"name" binding:"required,max=160"`
	DatasetID string      `json:"datasetId" binding:"required,uuid"`
	Cases     []eval.Case `json:"cases" binding:"min=1,max=25,dive"`
}
