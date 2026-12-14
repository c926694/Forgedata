package catalog

import (
	"encoding/json"
	"time"
)

type Dataset struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Source    string     `db:"source_uri" json:"source_uri"`
	Batch     *string    `db:"active_batch" json:"active_batch"`
	Published *time.Time `db:"last_published_at" json:"last_published_at"`
}

type BatchRecord struct {
	ID      string     `json:"id"`
	Status  string     `json:"status"`
	Count   *int       `db:"row_count" json:"row_count"`
	Date    *time.Time `db:"data_at" json:"data_at"`
	Error   *string    `json:"error"`
	Created time.Time  `db:"created_at" json:"created_at"`
	File    string     `db:"source_name" json:"source_name"`
}

type DraftState struct {
	DraftYAML         *string `db:"draft_yaml" json:"-"`
	PublishedYAML     *string `db:"published_yaml" json:"-"`
	Revision          int     `json:"revision"`
	Draft             []byte  `json:"-"`
	Published         []byte  `json:"-"`
	PublishedRevision *int    `db:"published_revision" json:"-"`
}

type ItemEditInput struct {
	ID          string   `json:"id" binding:"omitempty,max=64"`
	Field       string   `json:"field"`
	Name        string   `json:"name" binding:"required,max=80"`
	Description string   `json:"description" binding:"required,max=2000"`
	Aliases     []string `json:"aliases" binding:"required,max=20,dive,required,max=120"`
	Enabled     *bool    `json:"enabled"`
	Formula     string   `json:"formula"`
	Dimensions  []string `json:"dimensions"`
	Unit        string   `json:"unit" binding:"max=24"`
}

type Change struct {
	Key      string `json:"key"`
	Section  string `json:"section"`
	Target   string `json:"target"`
	Property string `json:"property"`
	Before   any    `json:"before"`
	Current  any    `json:"current"`
	After    any    `json:"after"`
	Conflict bool   `json:"conflict"`
}

type Proposal struct {
	ID            string            `json:"id"`
	Status        string            `json:"status"`
	Version       int               `json:"version"`
	Revision      int               `json:"revision"`
	Ready         bool              `json:"ready"`
	Original      string            `json:"originalYaml"`
	YAML          string            `json:"yaml"`
	Saved         string            `json:"savedYaml,omitempty"`
	SavedRevision int               `json:"savedRevision,omitempty"`
	Decisions     map[string]string `json:"decisions,omitempty"`
	Diff          []Change          `json:"diff"`
	Messages      []map[string]any  `json:"messages"`
}

type ProposalSummary struct {
	ID      string    `json:"id"`
	Target  *string   `json:"target"`
	Author  string    `json:"author"`
	Status  string    `json:"status"`
	Updated time.Time `db:"updated_at" json:"updated_at"`
}

type ProposalActionInput struct {
	Version  int               `json:"version"`
	Revision int               `json:"revision"`
	Text     string            `json:"text"`
	Decision string            `json:"decision"`
	Reason   string            `json:"reason"`
	Choices  map[string]string `json:"choices"`
}

type DraftResponse struct {
	Catalog   json.RawMessage `json:"catalog"`
	YAML      string          `json:"yaml"`
	Revision  int             `json:"revision"`
	Published any             `json:"published"`
}
