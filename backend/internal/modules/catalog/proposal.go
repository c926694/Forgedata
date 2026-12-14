package catalog

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/goccy/go-yaml"
	"github.com/google/uuid"
)

func (v Change) find(d query.Document) query.Entry {
	rows, key := d.Metrics, "id"
	switch v.Section {
	case "column":
		rows, key = d.Tables[0].Columns, "name"
	case "dimension":
		rows, key = d.Dimensions, "field"
	case "metric":
	default:
		return nil
	}
	for _, row := range rows {
		if row[key] == v.Target {
			return row
		}
	}
	return nil
}

func (v Change) apply(d *query.Document) bool {
	item := v.find(*d)
	if v.Property == "create" && v.Section == "metric" {
		obj, ok := v.After.(map[string]any)
		if !ok || obj["id"] != v.Target || item != nil {
			return false
		}
		d.Metrics = append(d.Metrics, obj)
		return true
	}
	if item == nil || !slices.Contains([]string{"aliases", "description", "enabled", "name", "dimensions", "formula", "sync_values", "unit"}, v.Property) {
		return false
	}
	item[v.Property] = v.After
	return true
}

func (s *Service) ListProposals(ctx context.Context, p authctx.Principal, datasetID string, review bool) ([]ProposalSummary, error) {
	if _, err := s.GetAuthorizedDataset(ctx, p, datasetID); err != nil {
		return nil, err
	}
	return s.store.ListProposals(ctx, datasetID, p.Account, review)
}

func (s *Service) CreateProposal(ctx context.Context, p authctx.Principal, authorName, datasetID string) (Proposal, error) {
	if _, err := s.GetAuthorizedDataset(ctx, p, datasetID); err != nil {
		return Proposal{}, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return Proposal{}, err
	}
	raw := st.Published
	if raw == nil {
		defaultDoc, err := query.DefaultDocument()
		if err != nil {
			return Proposal{}, err
		}
		raw, err = json.Marshal(defaultDoc)
		if err != nil {
			return Proposal{}, err
		}
	}
	y, err := yaml.JSONToYAML(raw)
	if err != nil {
		return Proposal{}, err
	}
	row := Proposal{
		ID:       uuid.NewString(),
		Version:  1,
		Status:   "draft",
		Original: string(y),
		YAML:     string(y),
		Diff:     []Change{},
		Messages: []map[string]any{},
	}
	data, err := json.Marshal(row)
	if err != nil {
		return Proposal{}, err
	}
	err = s.store.CreateProposal(ctx, row.ID, datasetID, p.Account, authorName, data)
	return row, err
}

func (s *Service) GetProposal(ctx context.Context, p authctx.Principal, datasetID, proposalID string, review bool) (Proposal, error) {
	if _, err := s.GetAuthorizedDataset(ctx, p, datasetID); err != nil {
		return Proposal{}, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return Proposal{}, err
	}
	var doc query.Document
	if err = json.Unmarshal(st.Draft, &doc); err != nil {
		return Proposal{}, err
	}
	return s.loadProposalWithConflicts(ctx, p, datasetID, proposalID, review, st.Revision, doc)
}

func (s *Service) MutateProposal(ctx context.Context, p authctx.Principal, datasetID, proposalID string, review, isTurn bool, in ProposalActionInput) (Proposal, error) {
	if _, err := s.GetAuthorizedDataset(ctx, p, datasetID); err != nil {
		return Proposal{}, err
	}
	st, err := s.loadCatalogState(ctx, datasetID)
	if err != nil {
		return Proposal{}, err
	}
	var doc query.Document
	if err = json.Unmarshal(st.Draft, &doc); err != nil {
		return Proposal{}, err
	}
	row, err := s.loadProposalWithConflicts(ctx, p, datasetID, proposalID, review, st.Revision, doc)
	if err != nil {
		return Proposal{}, err
	}
	if row.Version != in.Version || review && row.Status != "pending" || !review && row.Status != "draft" && row.Status != "returned" {
		return Proposal{}, httputil.NewError(409, "建议状态已改变")
	}

	saveCatalog := false
	switch {
	case isTurn:
		// 调用目录编辑 Agent 生成变更列表并校验预览文档。
		if err = s.applyProposalTurn(ctx, datasetID, &row, in.Text); err != nil {
			return Proposal{}, err
		}
	case !review && row.Ready:
		row.Status = "pending"
	case review && in.Decision == "return":
		row.Status = "returned"
		row.Messages = append(row.Messages, map[string]any{"role": "assistant", "content": in.Reason})
	case review && in.Decision == "accept":
		// 管理员接受建议时合入目录草稿并校验冲突。
		if err = s.acceptProposalIntoDraft(ctx, datasetID, st, &doc, &row, in); err != nil {
			return Proposal{}, err
		}
		saveCatalog = true
	default:
		return Proposal{}, httputil.NewError(400, "无效审核操作")
	}

	row.Version++
	data, err := json.Marshal(row)
	if err != nil {
		return Proposal{}, err
	}
	var catalogDraft []byte
	if saveCatalog {
		catalogDraft, err = json.Marshal(doc)
		if err != nil {
			return Proposal{}, err
		}
	}
	target := "新建议"
	if len(row.Diff) > 0 {
		target = row.Diff[0].Target
	}
	catalogConflict, proposalConflict, err := s.store.SaveProposalMutation(ctx, datasetID, proposalID, saveCatalog, catalogDraft, st.Revision, row.Version, row.Status, target, data, in.Version)
	if err != nil {
		return Proposal{}, err
	}
	if catalogConflict {
		return Proposal{}, httputil.NewError(409, "目录已更新")
	}
	if proposalConflict {
		return Proposal{}, httputil.NewError(409, "建议已更新")
	}
	return row, nil
}

func (s *Service) loadProposalWithConflicts(ctx context.Context, p authctx.Principal, datasetID, proposalID string, review bool, revision int, doc query.Document) (Proposal, error) {
	data, err := s.store.FindProposalDetail(ctx, datasetID, p.Account, proposalID, review)
	if err != nil {
		return Proposal{}, err
	}
	var row Proposal
	if err = json.Unmarshal(data, &row); err != nil {
		return Proposal{}, err
	}
	row.Revision = revision
	for i, v := range row.Diff {
		current := v.find(doc)
		row.Diff[i].Current = current[v.Property]
		row.Diff[i].Conflict = !reflect.DeepEqual(v.Before, current[v.Property]) || v.Property == "create" && current != nil
	}
	return row, nil
}

func (s *Service) applyProposalTurn(ctx context.Context, datasetID string, row *Proposal, text string) error {
	var preview query.Document
	if err := yaml.Unmarshal([]byte(row.YAML), &preview); err != nil {
		return err
	}
	row.Messages = append(row.Messages, map[string]any{"role": "user", "content": text})
	var answer struct {
		Message string
		Changes []Change
	}
	if err := s.editor.EditCatalog(ctx, map[string]any{"catalog": preview, "messages": row.Messages, "request": text}, &answer); err != nil {
		return err
	}
	for _, v := range answer.Changes {
		v.Key = v.Section + "." + v.Target + "." + v.Property
		v.Before = v.find(preview)[v.Property]
		if !v.apply(&preview) {
			return httputil.NewError(400, "建议中包含无效字段")
		}
		i := slices.IndexFunc(row.Diff, func(d Change) bool { return d.Key == v.Key })
		if i < 0 {
			row.Diff = append(row.Diff, v)
		} else {
			row.Diff[i].After = v.After
		}
	}
	if err := s.validateCatalog(ctx, datasetID, preview); err != nil {
		return err
	}
	y, err := yaml.Marshal(preview)
	if err != nil {
		return err
	}
	row.YAML = string(y)
	row.Ready = len(row.Diff) > 0
	row.Status = "draft"
	row.Messages = append(row.Messages, map[string]any{"role": "assistant", "content": answer.Message})
	return nil
}

func (s *Service) acceptProposalIntoDraft(ctx context.Context, datasetID string, st DraftState, doc *query.Document, row *Proposal, in ProposalActionInput) error {
	if st.Revision != in.Revision {
		return httputil.NewError(409, "草稿已更新")
	}
	for _, v := range row.Diff {
		if v.Conflict && in.Choices[v.Key] == "keep" {
			continue
		}
		if v.Conflict && in.Choices[v.Key] != "apply" || !v.apply(doc) {
			return httputil.NewError(409, "请处理目录冲突")
		}
	}
	if err := versionMetrics(st.Draft, *doc); err != nil {
		return err
	}
	if err := s.validateCatalog(ctx, datasetID, *doc); err != nil {
		return err
	}
	y, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	row.Saved = string(y)
	row.SavedRevision = st.Revision + 1
	row.Decisions = in.Choices
	row.Status = "accepted"
	return nil
}
