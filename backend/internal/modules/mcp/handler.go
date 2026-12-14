package mcp

import (
	"net/http"

	"github.com/c926694/Forgedata/backend/internal/middleware"
	"github.com/gin-gonic/gin"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) handle(c *gin.Context) {
	srv := h.service.NewServer(middleware.Principal(c))
	httpHandler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	httpHandler.ServeHTTP(c.Writer, c.Request)
}
