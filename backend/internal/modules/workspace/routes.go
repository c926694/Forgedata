package workspace

import "github.com/gin-gonic/gin"

func RegisterRoutes(api *gin.RouterGroup, h *Handler, admin gin.HandlerFunc) {
	api.GET("/conversations", h.listConversations)
	api.POST("/conversations", h.createConversation)
	api.PATCH("/conversations/:id", h.renameConversation)

	api.GET("/preferences", h.listPreferences)
	api.PUT("/preferences", h.setPreference)
	api.DELETE("/preferences/:dataset/:name", h.deletePreference)

	api.POST("/query", h.streamQuery)
	api.GET("/runs", h.listRuns)
	api.GET("/sql/results", h.listResultSummaries)
	api.GET("/runs/:id", h.getRun)
	api.GET("/runs/:id/evidence", h.getRunEvidence)
	api.POST("/runs/:id/feedback", h.saveFeedback)
	api.POST("/runs/:id/cancel", h.cancelRun)
	api.POST("/sql/suggest", h.suggestSQL)

	api.GET("/admin/evaluations", admin, h.listEvaluations)
	api.POST("/admin/evaluations", admin, h.createEvaluation)
}
