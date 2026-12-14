package development

import (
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

func (h *Handler) overview(c *gin.Context) {
	out, err := h.service.Overview(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) listAssets(c *gin.Context) {
	out, err := h.service.ListAssets(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) saveJob(c *gin.Context) {
	var in SaveJobInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.SaveJob(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) performAction(c *gin.Context) {
	var in JobActionInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.PerformAction(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, gin.H{"id": id})
	}
}

func (h *Handler) submitMetric(c *gin.Context) {
	var in SubmitMetricInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.SubmitMetric(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) reviewMetric(c *gin.Context) {
	var in ReviewMetricInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.ReviewMetric(c.Request.Context(), middleware.Principal(c), in)) {
		c.JSON(200, in)
	}
}
