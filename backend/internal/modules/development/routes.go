package development

import "github.com/gin-gonic/gin"

func RegisterRoutes(api *gin.RouterGroup, h *Handler, admin gin.HandlerFunc) {
	group := api.Group("/admin/development", admin)
	group.GET("/:id", h.overview)
	group.GET("/:id/assets", h.listAssets)
	group.POST("/metrics/submit", h.submitMetric)
	group.POST("/metrics/review", h.reviewMetric)
	group.POST("/save", h.saveJob)
	group.POST("/action", h.performAction)
}
