package retrieval

import (
	"context"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"golang.org/x/sync/errgroup"
)

type Matches struct{ Metrics, Fields, Values []obj }

func Search(ctx context.Context, scope query.Scope, question string) (Matches, error) {
	var m Matches
	name := collection
	if scope.Document != nil {
		name = Collection(scope.Dataset, scope.Revision)
	}
	g, work := errgroup.WithContext(ctx)
	g.Go(func() error {
		filters := []obj{}
		if len(scope.Stores) > 0 {
			filters = append(filters, obj{"terms": obj{"store": scope.Stores}})
		}
		var out struct {
			Hits struct {
				Hits []struct {
					Document obj `json:"_source"`
				}
			}
		}
		body := obj{"size": 10, "query": obj{"bool": obj{"filter": filters, "must": obj{"match": obj{"text": question}}}}}
		if err := request(work, "POST", index(scope.Batch)+"/_search", body, &out); err != nil {
			return err
		}
		for _, hit := range out.Hits.Hits {
			m.Values = append(m.Values, hit.Document)
		}
		return nil
	})
	g.Go(func() error {
		vecs, err := vectors(work, []string{question})
		if err != nil {
			return err
		}
		searches, sub := errgroup.WithContext(work)
		for kind, target := range map[string]*[]obj{"metric": &m.Metrics, "field": &m.Fields} {
			searches.Go(func() error {
				body := obj{"collectionName": name, "data": vecs, "filter": "kind == '" + kind + "'", "outputFields": []string{"description"}, "limit": 4, "consistencyLevel": "Strong"}
				return request(sub, "POST", milvus+"entities/search", body, target)
			})
		}
		return searches.Wait()
	})
	err := g.Wait()
	return m, err
}
