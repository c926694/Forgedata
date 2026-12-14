package workbench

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

func (h *Handler) listSources(c *gin.Context) {
	rows, err := h.service.ListSources(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) listScripts(c *gin.Context) {
	rows, err := h.service.ListScripts(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) saveScript(c *gin.Context) {
	var in SaveScriptInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.SaveScript(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) executeSQL(c *gin.Context) {
	var in ExecuteSQLInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	table, err := h.service.ExecuteSQL(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, table)
	}
}

func (h *Handler) listCards(c *gin.Context) {
	rows, err := h.service.ListCards(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) saveCard(c *gin.Context) {
	var in Card
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.SaveCard(c.Request.Context(), middleware.Principal(c), c.Param("id"), in)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) queryCard(c *gin.Context) {
	var in QueryCardInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	out, err := h.service.QueryCard(c.Request.Context(), middleware.Principal(c), c.Param("id"), in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) deleteCard(c *gin.Context) {
	if !httputil.HandleError(c, h.service.DeleteCard(c.Request.Context(), middleware.Principal(c), c.Param("id"))) {
		c.Status(204)
	}
}

func (h *Handler) updateCard(c *gin.Context) {
	var in Card
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.UpdateCard(c.Request.Context(), middleware.Principal(c), c.Param("id"), in)) {
		c.Status(204)
	}
}

func (h *Handler) boardAction(c *gin.Context) {
	var in BoardActionInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.BoardAction(c.Request.Context(), middleware.Principal(c), in)) {
		c.Status(204)
	}
}

func (h *Handler) reorderCards(c *gin.Context) {
	var in ReorderCardsInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.ReorderCards(c.Request.Context(), middleware.Principal(c), in)) {
		c.Status(204)
	}
}

func (h *Handler) listCampaigns(c *gin.Context) {
	rows, err := h.service.ListCampaigns()
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) campaignProducts(c *gin.Context) {
	rows, err := h.service.CampaignDetail(c.Param("id"), false)
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) campaignAudiences(c *gin.Context) {
	rows, err := h.service.CampaignDetail(c.Param("id"), true)
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) saveCampaignCard(c *gin.Context) {
	var in struct {
		Board string `binding:"required,max=160"`
	}
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.SaveCampaignCard(c.Request.Context(), middleware.Principal(c), c.Param("id"), in.Board)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) analyzeCampaign(c *gin.Context) {
	var in AnalyzeCampaignInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	out, err := h.service.AnalyzeCampaign(c.Request.Context(), in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}
