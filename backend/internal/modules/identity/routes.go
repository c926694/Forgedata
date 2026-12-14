package identity

import "github.com/gin-gonic/gin"

// RegisterPublicRoutes 注册无需登录的认证入口。
func RegisterPublicRoutes(api *gin.RouterGroup, h *Handler) {
	api.POST("/login", h.login)
	api.POST("/logout", h.logout)
}

// RegisterAuthenticatedRoutes 注册仅需登录（不限定工作区）的用户资料接口。
func RegisterAuthenticatedRoutes(api *gin.RouterGroup, h *Handler) {
	api.GET("/profile", h.profile)
}

// RegisterAuthorizedRoutes 注册工作区内的权限申请、成员管理、审计与数据治理接口。
func RegisterAuthorizedRoutes(api *gin.RouterGroup, h *Handler, admin gin.HandlerFunc) {
	members := api.Group("/admin/members", admin)
	members.GET("", h.listMembers)
	members.POST("", h.mutateMember)
	members.PATCH("/:id", h.mutateMember)
	members.DELETE("/:id", h.mutateMember)
	members.POST("/:id/token", h.issueToken)

	api.GET("/admin/audit", admin, h.listAudit)

	governance := api.Group("/admin/governance", admin)
	governance.GET("/:id", h.governance)
	governance.POST("/assign", h.assignAsset)
	governance.POST("/request", h.recoverBatch)
	governance.POST("/review", h.recoverBatch)

	api.GET("/access", h.listAccess)
	api.POST("/access", h.createAccess)
	api.POST("/access/:id", admin, h.reviewAccess)
}
