package workbench

import "github.com/gin-gonic/gin"

func RegisterRoutes(api *gin.RouterGroup, h *Handler) {
	api.GET("/sources/:id", h.listSources)
	api.GET("/sql/scripts", h.listScripts)
	api.GET("/sql/history/:id", h.listScripts)
	api.POST("/sql/scripts", h.saveScript)
	api.POST("/sql/execute", h.executeSQL)

	api.GET("/cards", h.listCards)
	api.POST("/sql/cards", h.saveCard)
	api.POST("/runs/:id/cards", h.saveCard)
	api.POST("/cards/:id/query", h.queryCard)
	api.POST("/boards/update", h.boardAction)
	api.POST("/cards/reorder", h.reorderCards)
	api.DELETE("/cards/:id", h.deleteCard)
	api.PUT("/cards/:id", h.updateCard)

	api.GET("/campaigns", h.listCampaigns)
	api.GET("/campaigns/:id", h.campaignProducts)
	api.GET("/campaigns/:id/audiences", h.campaignAudiences)
	api.POST("/campaigns/analyze", h.analyzeCampaign)
	api.POST("/campaigns/:id/cards", h.saveCampaignCard)
}
