package catalog

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
)

const datasetCols = "SELECT id,name,source_uri,active_batch,last_published_at FROM datasets WHERE tenant_id=?"

type Store struct {
	db *sqlx.DB
}

func NewStore(db *sqlx.DB) *Store {
	return &Store{db: db}
}

func (s *Store) ListDatasets(ctx context.Context, tenant string) ([]Dataset, error) {
	var rows []Dataset
	err := s.db.SelectContext(ctx, &rows, datasetCols+" ORDER BY last_published_at DESC", tenant)
	return rows, err
}

func (s *Store) FindDataset(ctx context.Context, tenant, id string) (Dataset, error) {
	var d Dataset
	err := s.db.GetContext(ctx, &d, datasetCols+" AND id=?", tenant, id)
	return d, err
}

func (s *Store) CreateDataset(ctx context.Context, id, tenant, name, sourceURI string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO datasets(id,tenant_id,name,source_uri) VALUES(?,?,?,?)", id, tenant, name, sourceURI)
	return err
}

func (s *Store) ListBatches(ctx context.Context, datasetID string) ([]BatchRecord, error) {
	rows := []BatchRecord{}
	err := s.db.SelectContext(ctx, &rows, "SELECT id,status,row_count,data_at,error,created_at,source_name FROM batches WHERE dataset_id=? ORDER BY created_at DESC LIMIT 50", datasetID)
	return rows, err
}

func (s *Store) BatchDataAt(ctx context.Context, batchID string) (*time.Time, error) {
	var date *time.Time
	err := s.db.GetContext(ctx, &date, "SELECT data_at FROM batches WHERE id=?", batchID)
	return date, err
}

func (s *Store) CreateQueuedBatch(ctx context.Context, batchID, datasetID string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO batches(id,dataset_id,status,source_name) VALUES(?,?,'queued','retail.csv')", batchID, datasetID)
	return err
}

func (s *Store) MarkBatchEnqueueFailed(ctx context.Context, batchID string) {
	_, _ = s.db.ExecContext(ctx, "UPDATE batches SET status='failed',error='任务入队失败' WHERE id=?", batchID)
}

func (s *Store) EnsureCatalogState(ctx context.Context, datasetID string, defaultDraft []byte) (DraftState, error) {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO catalogs(dataset_id,draft) VALUES(?,?) ON DUPLICATE KEY UPDATE dataset_id=dataset_id", datasetID, defaultDraft); err != nil {
		return DraftState{}, err
	}
	var st DraftState
	err := s.db.GetContext(ctx, &st, "SELECT revision,draft,published,published_revision,draft_yaml,published_yaml FROM catalogs WHERE dataset_id=?", datasetID)
	return st, err
}

func (s *Store) PublishCatalog(ctx context.Context, datasetID string, revision int) error {
	_, err := s.db.ExecContext(ctx, "UPDATE catalogs SET published=draft,published_yaml=draft_yaml,published_revision=revision WHERE dataset_id=? AND revision=?", datasetID, revision)
	return err
}

func (s *Store) UpdateCatalogDraft(ctx context.Context, datasetID string, draft []byte, yamlText *string, expectedRevision int) (int64, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE catalogs SET draft=?,draft_yaml=?,revision=revision+1 WHERE dataset_id=? AND revision=?", draft, yamlText, datasetID, expectedRevision)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ListProposals(ctx context.Context, datasetID, accountID string, review bool) ([]ProposalSummary, error) {
	where, args := "dataset_id=?", []any{datasetID}
	if review {
		where += " AND status IN ('pending','accepted','returned')"
	} else {
		where += " AND account_id=?"
		args = append(args, accountID)
	}
	rows := []ProposalSummary{}
	err := s.db.SelectContext(ctx, &rows, "SELECT id,target,author,status,updated_at FROM proposals WHERE "+where+" ORDER BY updated_at DESC", args...)
	return rows, err
}

func (s *Store) CreateProposal(ctx context.Context, id, datasetID, accountID, author string, detail []byte) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO proposals(id,dataset_id,account_id,author,detail) VALUES(?,?,?,?,?)", id, datasetID, accountID, author, detail)
	return err
}

func (s *Store) FindProposalDetail(ctx context.Context, datasetID, accountID, proposalID string, review bool) ([]byte, error) {
	where, args := "dataset_id=?", []any{datasetID}
	if review {
		where += " AND status IN ('pending','accepted','returned')"
	} else {
		where += " AND account_id=?"
		args = append(args, accountID)
	}
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT detail FROM proposals WHERE "+where+" AND id=?", append(args, proposalID)...)
	return data, err
}

func (s *Store) SaveProposalMutation(ctx context.Context, datasetID, proposalID string, saveCatalog bool, catalogDraft []byte, catalogRev int, nextVersion int, status, target string, detail []byte, expectedVersion int) (catalogConflict, proposalConflict bool, err error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	if saveCatalog {
		res, err := tx.ExecContext(ctx, "UPDATE catalogs SET draft=?,draft_yaml=NULL,revision=revision+1 WHERE dataset_id=? AND revision=?", catalogDraft, datasetID, catalogRev)
		if err != nil {
			return false, false, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, false, err
		}
		if n == 0 {
			return true, false, nil
		}
	}
	res, err := tx.ExecContext(ctx, "UPDATE proposals SET version=?,status=?,target=?,detail=? WHERE id=? AND version=?", nextVersion, status, target, detail, proposalID, expectedVersion)
	if err != nil {
		return false, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, false, err
	}
	if n == 0 {
		return false, true, nil
	}
	return false, false, tx.Commit()
}
