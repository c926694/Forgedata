package identity

import (
	"net/http"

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

func (h *Handler) login(c *gin.Context) {
	var in struct {
		Username string `binding:"required,max=100"`
		Password string `binding:"required,max=200"`
	}
	if !httputil.BindJSON(c, &in) {
		return
	}
	token, profile, err := h.service.Login(c.Request.Context(), c.ClientIP(), in.Username, in.Password)
	if httputil.HandleError(c, err) {
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.CookieName, token, 604800, "/", "", false, true)
	c.JSON(200, profile)
}

func (h *Handler) logout(c *gin.Context) {
	token, _ := c.Cookie(middleware.CookieName)
	if httputil.HandleError(c, h.service.Logout(c.Request.Context(), token)) {
		return
	}
	c.SetCookie(middleware.CookieName, "", -1, "/", "", false, true)
	c.Status(204)
}

func (h *Handler) profile(c *gin.Context) {
	c.JSON(200, middleware.Profile(c))
}

func (h *Handler) listMembers(c *gin.Context) {
	members, err := h.service.ListMembers(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, members)
	}
}

func (h *Handler) mutateMember(c *gin.Context) {
	var in UpsertMemberInput
	if c.Request.Method != "DELETE" && !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.MutateMember(c.Request.Context(), middleware.Principal(c), c.Request.Method, c.Param("id"), in)
	if !httputil.HandleError(c, err) {
		c.JSON(200, gin.H{"id": id})
	}
}

func (h *Handler) issueToken(c *gin.Context) {
	p := middleware.Principal(c)
	token, err := h.service.IssueServiceToken(c.Request.Context(), p, c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, gin.H{"tenantId": p.Tenant, "token": token})
	}
}

func (h *Handler) listAudit(c *gin.Context) {
	out, err := h.service.ListAudit(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) listAccess(c *gin.Context) {
	out, err := h.service.ListAccessRequests(c.Request.Context(), middleware.Principal(c))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) createAccess(c *gin.Context) {
	var in CreateAccessInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	id, err := h.service.CreateAccessRequest(c.Request.Context(), middleware.Principal(c), in)
	if !httputil.HandleError(c, err) {
		c.JSON(201, gin.H{"id": id})
	}
}

func (h *Handler) reviewAccess(c *gin.Context) {
	var in struct {
		Approve *bool `binding:"required"`
	}
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.ReviewAccessRequest(c.Request.Context(), middleware.Principal(c), c.Param("id"), *in.Approve)) {
		c.Status(204)
	}
}

func (h *Handler) governance(c *gin.Context) {
	out, err := h.service.GovernanceOverview(c.Request.Context(), middleware.Principal(c), c.Param("id"))
	if !httputil.HandleError(c, err) {
		c.JSON(200, out)
	}
}

func (h *Handler) assignAsset(c *gin.Context) {
	var in AssignAssetInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.AssignAsset(c.Request.Context(), middleware.Principal(c), in)) {
		c.Status(204)
	}
}

func (h *Handler) recoverBatch(c *gin.Context) {
	var in RecoverBatchInput
	if !httputil.BindJSON(c, &in) {
		return
	}
	if !httputil.HandleError(c, h.service.RecoverBatch(c.Request.Context(), middleware.Principal(c), in)) {
		c.Status(204)
	}
}
