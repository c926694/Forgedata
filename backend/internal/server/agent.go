package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/gin-gonic/gin"
	"time"
)

func (s *Server) agentRoutes(api *gin.RouterGroup) {
	api.GET("/preferences", s.preferences)
	api.PUT("/preferences", s.setPreference)
	api.DELETE("/preferences/:dataset/:name", s.deletePreference)
	api.POST("/runs/:id/feedback", s.runs)
	api.POST("/query", s.stream)
	api.GET("/runs", s.runs)
	api.GET("/sql/results", s.runs)
	api.GET("/runs/:id", s.runs)
	api.GET("/runs/:id/evidence", s.runs)
	api.POST("/runs/:id/cancel", func(c *gin.Context) {
		if !s.Agent.Cancel(principal(c), c.Param("id")) {
			fail(c, 404, "未找到运行中的请求")
			return
		}
		c.Status(204)
	})
	api.POST("/sql/suggest", s.suggest)
}
func (s *Server) runs(c *gin.Context) {
	id := c.Param("id")
	rows, err := s.Agent.Records(c, principal(c), id, c.Query("conversationId"))
	if failed(c, err) {
		return
	}
	if id == "" {
		if c.FullPath() == "/api/sql/results" {
			items := []gin.H{}
			for _, row := range rows {
				if row.Status == "succeeded" && row.Intent != nil && (*row.Intent == "query" || *row.Intent == "analysis") {
					items = append(items, gin.H{"id": row.ID, "question": row.Question, "created_at": row.Created})
				}
			}
			c.JSON(200, items)
			return
		}
		c.JSON(200, rows)
		return
	}
	if len(rows) == 0 {
		fail(c, 404, "找不到运行记录")
		return
	}
	if c.Request.Method == "POST" {
		var f feedback
		if !bind(c, &f) {
			return
		}
		_, err = s.App.ExecContext(c, "INSERT INTO feedback VALUES(?,?,?) ON DUPLICATE KEY UPDATE rating=?,reason=?", id, f.Rating, f.Reason, f.Rating, f.Reason)
		if !failed(c, err) {
			c.JSON(200, f)
		}
		return
	}
	if c.FullPath() == "/api/runs/:id/evidence" {
		evidence := rows[0].Evidence
		if len(evidence) == 0 {
			evidence = json.RawMessage("[]")
		}
		var f feedback
		out := gin.H{"steps": evidence}
		err = s.App.GetContext(c, &f, "SELECT rating,reason FROM feedback WHERE run_id=?", id)
		if err == nil {
			out["feedback"] = f
		} else if err != sql.ErrNoRows && failed(c, err) {
			return
		}
		c.JSON(200, out)
		return
	}
	c.JSON(200, rows[0])
}
func (s *Server) suggest(c *gin.Context) {
	var in struct {
		DatasetID  string   `json:"datasetId" binding:"omitempty,uuid"`
		Columns    []string `binding:"required_without=DatasetID,max=40,dive,required,max=160"`
		Question   string   `binding:"required,max=1000"`
		InitialSQL string   `binding:"max=16000"`
		Editor     *agent.Editor
	}
	if !bind(c, &in) {
		return
	}
	if in.DatasetID == "" {
		if len(in.Columns) == 0 {
			fail(c, 400, "请选择结果列")
			return
		}
		sql, err := s.Agent.ResultSQL(c.Request.Context(), in.Question, in.Columns)
		if !failed(c, err) {
			c.JSON(200, gin.H{"sql": sql})
		}
		return
	}
	req := agent.Request{DatasetID: in.DatasetID, Question: in.Question, Editor: in.Editor, InitialSQL: in.InitialSQL}
	if req.Editor == nil {
		req.Editor = &agent.Editor{}
	}
	result, err := s.Agent.Run(c.Request.Context(), principal(c), req, nil)
	if failed(c, err) {
		return
	}
	if result.Status == "failed" {
		fail(c, 400, result.Message)
		return
	}
	c.JSON(200, gin.H{"runId": result.ID, "sql": result.SQL, "message": result.Message})
}
func (s *Server) stream(c *gin.Context) {
	var req agent.Request
	if !bind(c, &req) {
		return
	}
	if req.ConversationID == "" || req.Editor != nil || req.InitialSQL != "" {
		fail(c, 400, "请指定问数会话")
		return
	}
	p := principal(c)
	parent := c.Request.Context()
	c.Header("Content-Type", "text/event-stream")
	c.Header("X-Accel-Buffering", "no")
	events := make(chan agent.Event, 16)
	var result agent.Result
	var err error
	// 页面断开后保存运行结果，主动取消由独立接口控制。
	go func() {
		defer close(events)
		result, err = s.Agent.Run(context.WithoutCancel(parent), p, req, func(e agent.Event) {
			select {
			case events <- e:
			case <-parent.Done():
			}
		})
	}()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-parent.Done():
			return
		case <-heartbeat.C:
			c.Writer.WriteString(": heartbeat\n\n")
		case event, ok := <-events:
			if !ok {
				if err != nil {
					c.SSEvent("failed", gin.H{"message": "无法完成问数，请检查数据集和会话状态"})
				} else {
					c.SSEvent("answer", gin.H{"id": result.ID, "message": result.Message})
					c.SSEvent("result", result)
				}
				c.Writer.Flush()
				return
			}
			c.SSEvent("stage", event)
		}
		c.Writer.Flush()
	}
}
