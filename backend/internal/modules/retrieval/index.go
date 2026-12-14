package retrieval

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/jmoiron/sqlx"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const milvus = "http://127.0.0.1:24530/v2/vectordb/"
const elastic = "http://127.0.0.1:24200/"
const collection = "retail_catalog"

type obj = map[string]any

var client = http.Client{Timeout: 30 * time.Second}

func request(ctx context.Context, method, url string, input, output any) error {
	var buf bytes.Buffer
	body, bulk := input.(*bytes.Buffer)
	content := "application/json"
	if bulk {
		content = "application/x-ndjson"
	} else {
		if err := json.NewEncoder(&buf).Encode(input); err != nil {
			return err
		}
		body = &buf
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", content)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("索引请求失败 %d %s", res.StatusCode, detail)
	}
	if strings.HasPrefix(url, milvus) {
		envelope := struct {
			Code    int
			Message string
			Data    any
		}{Data: output}
		if err = json.NewDecoder(res.Body).Decode(&envelope); err != nil {
			return err
		}
		if envelope.Code != 0 {
			return errors.New(envelope.Message)
		}
		return nil
	}
	return json.NewDecoder(res.Body).Decode(output)
}
func vectors(ctx context.Context, texts []string) ([][]float32, error) {
	var response struct {
		Data []struct{ Embedding []float32 }
	}
	err := request(ctx, "POST", "http://127.0.0.1:21435/v1/embeddings", obj{"model": "BAAI/bge-small-zh-v1.5", "input": texts}, &response)
	if err != nil {
		return nil, err
	}
	if len(response.Data) != len(texts) {
		return nil, errors.New("向量数量不符")
	}
	out := make([][]float32, len(texts))
	for i, item := range response.Data {
		out[i] = item.Embedding
	}
	return out, nil
}

// 同一份指标与字段定义供所有零售数据集使用，实际交易取值按批次独立索引。
func Catalog(ctx context.Context) error {
	return Publish(ctx, collection, query.Metrics, nil)
}
func Collection(id string, revision int) string {
	return fmt.Sprintf("catalog_%s_%d", strings.ReplaceAll(id, "-", ""), revision)
}
func Publish(ctx context.Context, collection string, metrics []query.Metric, doc *query.Document) error {
	var state struct{ Has bool }
	if err := request(ctx, "POST", milvus+"collections/has", obj{"collectionName": collection}, &state); err != nil {
		return err
	}
	if !state.Has {
		if err := request(ctx, "POST", milvus+"collections/create", obj{"collectionName": collection, "dimension": 512, "metricType": "COSINE", "autoID": false}, nil); err != nil {
			return err
		}
	}
	texts := []string{}
	for _, m := range metrics {
		texts = append(texts, m.ID+" "+m.Name+" "+m.Description+" "+strings.Join(m.Aliases, " "))
	}
	fields := []string{}
	for k, v := range query.Columns {
		fields = append(fields, k+" "+v)
	}
	if doc != nil {
		fields = nil
		for _, col := range doc.Tables[0].Columns {
			if col["enabled"] == true {
				fields = append(fields, fmt.Sprint(col["name"], " ", col["description"], " ", col["aliases"]))
			}
		}
		for _, dim := range doc.Dimensions {
			if dim["enabled"] == true {
				fields = append(fields, fmt.Sprint(dim["field"], " ", dim["name"], " ", dim["aliases"]))
			}
		}
	}
	sort.Strings(fields)
	texts = append(texts, fields...)
	vecs, err := vectors(ctx, texts)
	if err != nil {
		return err
	}
	docs := []obj{}
	for i, text := range texts {
		kind := "metric"
		if i >= len(metrics) {
			kind = "field"
		}
		docs = append(docs, obj{"id": i + 1, "vector": vecs[i], "kind": kind, "description": text})
	}
	return request(ctx, "POST", milvus+"entities/upsert", obj{"collectionName": collection, "data": docs}, nil)
}
func index(batch string) string { return elastic + "retail-" + batch }
func Values(ctx context.Context, db *sqlx.DB, batch string) error {
	var response obj
	req, err := http.NewRequestWithContext(ctx, "HEAD", index(batch), nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode == 404 {
		if err := request(ctx, "PUT", index(batch), obj{"settings": obj{"number_of_replicas": 0}, "mappings": obj{"properties": obj{"store": obj{"type": "keyword"}, "text": obj{"type": "text"}}}}, &response); err != nil {
			return err
		}
	} else if res.StatusCode != 200 {
		return fmt.Errorf("索引检查失败 %d", res.StatusCode)
	}
	rows, err := db.QueryxContext(ctx, "SELECT DISTINCT store,country,sku,product,channel FROM retail_lines WHERE batch_id=?", batch)
	if err != nil {
		return err
	}
	defer rows.Close()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	seen := map[string]bool{}
	for rows.Next() {
		var store, country, sku, product, channel string
		if err = rows.Scan(&store, &country, &sku, &product, &channel); err != nil {
			return err
		}
		for field, value := range map[string]string{"country": country, "store": store, "sku": sku, "product": product, "channel": channel} {
			if value == "" {
				continue
			}
			id := fmt.Sprintf("%x", sha256.Sum256([]byte(store+"\x00"+field+"\x00"+value)))
			if seen[id] {
				continue
			}
			seen[id] = true
			if err = enc.Encode(obj{"index": obj{"_id": id}}); err != nil {
				return err
			}
			if err = enc.Encode(obj{"store": store, "field": field, "text": value}); err != nil {
				return err
			}
		}
		if buf.Len() > 2<<20 {
			if err = flush(ctx, batch, &buf); err != nil {
				return err
			}
			buf.Reset()
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = flush(ctx, batch, &buf); err != nil {
		return err
	}
	return request(ctx, "POST", index(batch)+"/_refresh", &bytes.Buffer{}, &response)
}
func flush(ctx context.Context, batch string, buf *bytes.Buffer) error {
	if buf.Len() == 0 {
		return nil
	}
	var out struct{ Errors bool }
	if err := request(ctx, "POST", index(batch)+"/_bulk?filter_path=errors", buf, &out); err != nil {
		return err
	}
	if out.Errors {
		return errors.New("维度写入失败")
	}
	return nil
}
