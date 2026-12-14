package catalog

import "github.com/gin-gonic/gin"

func RegisterRoutes(api *gin.RouterGroup, h *Handler, admin gin.HandlerFunc) {
	api.GET("/datasets", h.listDatasets)
	api.GET("/catalog/:id", h.publishedCatalog)

	adminDatasets := api.Group("/admin/datasets", admin)
	adminDatasets.POST("", h.createDataset)
	adminDatasets.GET("/:id", h.datasetDetail)
	adminDatasets.POST("/:id/import", h.uploadCSV)
	adminDatasets.GET("/:id/catalog-draft", h.getDraft)
	adminDatasets.PUT("/:id/catalog-draft", h.saveDraft)
	adminDatasets.PUT("/:id/metric", h.editMetric)
	adminDatasets.PUT("/:id/dimension", h.editDimension)
	adminDatasets.POST("/:id/publish", h.publishDraft)
	adminDatasets.POST("/:id/refresh-values", h.refreshValues)

	memberProposals := api.Group("/datasets/:id/catalog-proposals")
	memberProposals.GET("", h.listProposals)
	memberProposals.POST("", h.createProposal)
	memberProposals.GET("/:proposal", h.getProposal)
	memberProposals.POST("/:proposal/turn", h.mutateProposal)
	memberProposals.POST("/:proposal/submit", h.mutateProposal)

	adminProposals := api.Group("/admin/datasets/:id/catalog-proposals", admin)
	adminProposals.GET("", h.listProposals)
	adminProposals.GET("/:proposal", h.getProposal)
	adminProposals.POST("/:proposal/review", h.mutateProposal)
}
