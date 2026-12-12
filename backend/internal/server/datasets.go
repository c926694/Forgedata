package server

import (
	"github.com/c926694/Forgedata/backend/internal/imports"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"io"
	"net/http"
	"os"
	"time"
)

type dataset struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Source    string     `db:"source_uri" json:"source_uri"`
	Batch     *string    `db:"active_batch" json:"active_batch"`
	Published *time.Time `db:"last_published_at" json:"last_published_at"`
}

const datasetsSQL = "SELECT id,name,source_uri,active_batch,last_published_at FROM datasets WHERE tenant_id=?"

func (s *Server) datasets(c *gin.Context) {
	p := principal(c)
	var rows []dataset
	if failed(c, s.App.SelectContext(c, &rows, datasetsSQL+" ORDER BY last_published_at DESC", p.Tenant)) {
		return
	}
	out := []dataset{}
	for _, d := range rows {
		if _, ok := p.Scope(d.ID); ok {
			out = append(out, d)
		}
	}
	c.JSON(200, out)
}
func admin(c *gin.Context) {
	if principal(c).Role != "admin" {
		fail(c, 403, "需要管理员权限")
	}
}
func (s *Server) newDataset(c *gin.Context) {
	var in struct {
		Name   string `binding:"required,max=120"`
		Source string `binding:"required,max=500"`
	}
	if !bind(c, &in) {
		return
	}
	id := uuid.NewString()
	_, err := s.App.ExecContext(c, "INSERT INTO datasets(id,tenant_id,name,source_uri) VALUES(?,?,?,?)", id, principal(c).Tenant, in.Name, in.Source)
	if !failed(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}
func (s *Server) getDataset(c *gin.Context, id string) (dataset, bool) {
	var d dataset
	p := principal(c)
	if _, ok := p.Scope(id); !ok {
		fail(c, 403, "没有数据集权限")
		return d, false
	}
	err := s.App.GetContext(c, &d, datasetsSQL+" AND id=?", p.Tenant, id)
	return d, !failed(c, err)
}
func (s *Server) detail(c *gin.Context) {
	d, ok := s.getDataset(c, c.Param("id"))
	if !ok {
		return
	}
	rows := []struct {
		ID      string     `json:"id"`
		Status  string     `json:"status"`
		Count   *int       `db:"row_count" json:"row_count"`
		Date    *time.Time `db:"data_at" json:"data_at"`
		Error   *string    `json:"error"`
		Created time.Time  `db:"created_at" json:"created_at"`
		File    string     `db:"source_name" json:"source_name"`
	}{}
	if failed(c, s.App.SelectContext(c, &rows, "SELECT id,status,row_count,data_at,error,created_at,source_name FROM batches WHERE dataset_id=? ORDER BY created_at DESC LIMIT 50", d.ID)) {
		return
	}
	c.JSON(200, gin.H{"dataset": d, "batches": rows, "canImport": true})
}
func (s *Server) upload(c *gin.Context) {
	d, ok := s.getDataset(c, c.Param("id"))
	if !ok {
		return
	}
	if failed(c, os.MkdirAll("../.local/imports", 0700)) {
		return
	}
	id := uuid.NewString()
	f, err := os.OpenFile(imports.File(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if failed(c, err) {
		return
	}
	_, err = io.Copy(f, http.MaxBytesReader(c.Writer, c.Request.Body, 512<<20))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(f.Name())
		fail(c, 400, "CSV 上传失败，文件上限 512 MiB")
		return
	}
	_, err = s.App.ExecContext(c, "INSERT INTO batches(id,dataset_id,status,source_name) VALUES(?,?,'queued','retail.csv')", id, d.ID)
	if failed(c, err) {
		os.Remove(f.Name())
		return
	}
	q := asynq.NewClient(imports.Queue())
	defer q.Close()
	_, err = q.Enqueue(asynq.NewTask(imports.Task, []byte(id)), asynq.MaxRetry(0), asynq.Timeout(30*time.Minute))
	if failed(c, err) {
		os.Remove(f.Name())
		s.App.Exec("UPDATE batches SET status='failed',error='任务入队失败' WHERE id=?", id)
		return
	}
	c.JSON(201, gin.H{"id": id})
}
