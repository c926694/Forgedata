package development

import (
	"encoding/json"
	"time"
)

type Job struct {
	Outputs  *json.RawMessage `json:"outputs,omitempty"`
	ID       string           `json:"id"`
	Tenant   string           `db:"tenant_id" json:"-"`
	Dataset  string           `db:"dataset_id" json:"datasetId"`
	Author   string           `db:"account_id" json:"-"`
	Name     string           `json:"name"`
	Layer    string           `json:"layer"`
	SQL      string           `db:"sql_text" json:"sql_text"`
	Parent   *string          `db:"parent_id" json:"parent_id"`
	Previous *string          `db:"previous_id" json:"previous_id"`
	Hour     *int             `db:"schedule_hour" json:"schedule_hour"`
	Min      int              `db:"min_rows" json:"min_rows"`
	State    string           `json:"state"`
	Created  time.Time        `db:"created_at" json:"created_at"`
	Inputs   []string         `json:"inputs"`
}

type Attempt struct {
	ID       string          `json:"id"`
	Job      string          `db:"job_id" json:"job_id"`
	Day      string          `db:"day" json:"business_day"`
	State    string          `json:"state"`
	Started  time.Time       `db:"started_at" json:"started_at"`
	Finished *time.Time      `db:"finished_at" json:"finished_at"`
	Seconds  *float64        `json:"seconds"`
	Result   json.RawMessage `json:"result"`
	Error    *string         `json:"error"`
	Proposal *string         `json:"proposal"`
	Reviewer *string         `json:"reviewer"`
	Retry    *string         `db:"retry_of" json:"retry_of"`
}

type SaveJobInput struct {
	Dataset string  `json:"datasetId" binding:"required,uuid"`
	Name    string  `json:"name" binding:"required,max=120"`
	Layer   string  `json:"layer" binding:"required,max=40"`
	SQL     string  `json:"sql" binding:"required,max=16000"`
	Min     int     `json:"minRows" binding:"min=0,max=500"`
	Hour    *int    `json:"hour" binding:"omitempty,min=0,max=23"`
	Parent  *string `json:"parent" binding:"omitempty,uuid"`
}

type JobActionInput struct {
	ID      string `json:"id" binding:"required,uuid"`
	Action  string `json:"action" binding:"required,oneof=publish run diagnose approve return"`
	Day     string `json:"day" binding:"required,datetime=2006-01-02"`
	Attempt string `json:"attempt"`
}

type SubmitMetricInput struct {
	DatasetID  string `json:"datasetId" binding:"required,uuid"`
	Name       string `json:"name" binding:"required,max=160"`
	Unit       string `json:"unit" binding:"max=64"`
	Definition string `json:"definition"`
	SQL        string `json:"sql" binding:"required"`
}

type ReviewMetricInput struct {
	ID    string `json:"id" binding:"uuid"`
	State string `json:"state" binding:"oneof=published disabled returned"`
}
