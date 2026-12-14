package workspace

import (
	"context"
	"time"

	"github.com/c926694/Forgedata/backend/internal/agent"
	"github.com/c926694/Forgedata/backend/internal/middleware"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) listConversations(c *gin.Context) {
	rows, err := h.service.ListConversations(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) createConversation(c *gin.Context) {
	id, err := h.service.CreateConversation(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) renameConversation(c *gin.Context) {
	var in struct {
		Title string `binding:"required,max=100"`
	}
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.RenameConversation(c.Request.Context(), middleware.Principal(c), c.Param("id"), in.Title)) {
		c.JSON(200, in)
	}
}

func (h *Handler) listPreferences(c *gin.Context) {
	rows, err := h.service.ListPreferences(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) setPreference(c *gin.Context) {
	var in SetPreferenceInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.SetPreference(c.Request.Context(), middleware.Principal(c), in)) {
		c.JSON(200, in)
	}
}

func (h *Handler) deletePreference(c *gin.Context) {
	if !httputil.HandleError(c, h.service.DeletePreference(c.Request.Context(), middleware.Principal(c), c.Param("dataset"), c.Param("name"))) {
		c.Status(204)
	}
}

func (h *Handler) listRuns(c *gin.Context) {
	rows, err := h.service.ListRuns(c.Request.Context(), middleware.Principal(c), c.Query("conversationId"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) listResultSummaries(c *gin.Context) {
	items, err := h.service.ListResultSummaries(c.Request.Context(), middleware.Principal(c), c.Query("conversationId"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, items)
	}
}

func (h *Handler) getRun(c *gin.Context) {
	row, err := h.service.GetRun(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, row)
	}
}

func (h *Handler) getRunEvidence(c *gin.Context) {
	out, err := h.service.GetRunEvidence(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) saveFeedback(c *gin.Context) {
	var in Feedback
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.SaveFeedback(c.Request.Context(), middleware.Principal(c), c.Param("id"), in)) {
		c.JSON(200, in)
	}
}

func (h *Handler) cancelRun(c *gin.Context) {
	if !h.service.CancelRun(middleware.Principal(c), c.Param("id")) {
		httputil.Fail(c, 404, "未找到运行中的请求")
		return
	}
	c.Status(204)
}

func (h *Handler) suggestSQL(c *gin.Context) {
	var in SuggestSQLInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	out, err := h.service.SuggestSQL(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) streamQuery(c *gin.Context) {
	var req agent.Request
	if !httputil.BindJSON(c, &req) {
		return
	}
	if req.ConversationID == "" || req.Editor != nil || req.InitialSQL != "" {
		httputil.Fail(c, 400, "请指定问数会话")
		return
	}
	p := middleware.Principal(c)
	parent := c.Request.Context()
	c.Header("Content-Type", "text/event-stream")
	c.Header("X-Accel-Buffering", "no")
	events := make(chan agent.Event, 16)
	var result agent.Result
	var err error
	// 页面断开后保存运行结果，主动取消由独立接口控制。
	go func() {
		defer close(events)
		result, err = h.service.RunQuery(context.WithoutCancel(parent), p, req, func(e agent.Event) {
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
			_, _ = c.Writer.WriteString(": heartbeat\n\n")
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

func (h *Handler) listEvaluations(c *gin.Context) {
	rows, err := h.service.ListEvaluations(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) createEvaluation(c *gin.Context) {
	var in EvaluationInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.CreateEvaluation(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(202, gin.H{"id": id})
	}
}
