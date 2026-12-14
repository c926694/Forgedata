package catalog

import (
	"net/http"
	"strings"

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

func (h *Handler) listDatasets(c *gin.Context) {
	rows, err := h.service.ListDatasets(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) createDataset(c *gin.Context) {
	var in struct {
		Name   string `binding:"required,max=120"`
		Source string `binding:"required,max=500"`
	}
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.CreateDataset(c.Request.Context(), middleware.Principal(c), in.Name, in.Source)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) datasetDetail(c *gin.Context) {
	out, err := h.service.DatasetDetail(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) uploadCSV(c *gin.Context) {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, 512<<20)
	id, err := h.service.UploadCSV(c.Request.Context(), middleware.Principal(c), c.Param("id"), body)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) publishedCatalog(c *gin.Context) {
	out, err := h.service.PublishedCatalog(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) getDraft(c *gin.Context) {
	out, err := h.service.GetDraft(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) saveDraft(c *gin.Context) {
	var in struct {
		Revision *int
		Yaml     string
	}
	if !httputil.BindJSON(c, &in) {
		return
	}
	out, err := h.service.SaveDraftYAML(c.Request.Context(), middleware.Principal(c), c.Param("id"), in.Revision, in.Yaml)
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) editMetric(c *gin.Context) {
	var in ItemEditInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	item, err := h.service.EditSingleItem(c.Request.Context(), middleware.Principal(c), c.Param("id"), true, in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, item)
	}
}

func (h *Handler) editDimension(c *gin.Context) {
	var in ItemEditInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	item, err := h.service.EditSingleItem(c.Request.Context(), middleware.Principal(c), c.Param("id"), false, in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, item)
	}
}

func (h *Handler) publishDraft(c *gin.Context) {
	var in struct {
		Revision *int
	}
	if c.Request.ContentLength != 0 && !httputil.BindJSON(c, &in) {
		return
	}
	st, err := h.service.PublishDraft(c.Request.Context(), middleware.Principal(c), c.Param("id"), in.Revision)
	if !httputil.HandleError(c, err) {
		c.JSON(200, st)
	}
}

func (h *Handler) refreshValues(c *gin.Context) {
	if !httputil.HandleError(c, h.service.RefreshValues(c.Request.Context(), middleware.Principal(c), c.Param("id"))) {
		c.Status(204)
	}
}

func (h *Handler) listProposals(c *gin.Context) {
	review := strings.HasPrefix(c.FullPath(), "/api/admin/")
	rows, err := h.service.ListProposals(c.Request.Context(), middleware.Principal(c), c.Param("id"), review)
	if !httputil.HandleError(c, err) {
		c.JSON(200, rows)
	}
}

func (h *Handler) createProposal(c *gin.Context) {
	row, err := h.service.CreateProposal(c.Request.Context(), middleware.Principal(c), middleware.Profile(c).Account.Name, c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(201, row)
	}
}

func (h *Handler) getProposal(c *gin.Context) {
	review := strings.HasPrefix(c.FullPath(), "/api/admin/")
	row, err := h.service.GetProposal(c.Request.Context(), middleware.Principal(c), c.Param("id"), c.Param("proposal"), review)
	if !httputil.HandleError(c, err) {
		c.JSON(200, row)
	}
}

func (h *Handler) mutateProposal(c *gin.Context) {
	var in ProposalActionInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	review := strings.HasPrefix(c.FullPath(), "/api/admin/")
	isTurn := strings.HasSuffix(c.FullPath(), "/turn")
	row, err := h.service.MutateProposal(c.Request.Context(), middleware.Principal(c), c.Param("id"), c.Param("proposal"), review, isTurn, in)
	if httputil.HandleError(c, err) {
		return
	}
	if isTurn {
		c.SSEvent("done", row)
		return
	}
	c.JSON(200, row)
}
