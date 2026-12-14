package middleware

import (
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

// OriginGuard 为 API 响应禁用缓存，并限制写请求的跨域来源。
func OriginGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		origin := c.GetHeader("Origin")
		if c.Request.Method != "GET" && origin != "" && origin != "http://localhost:24100" && origin != "http://127.0.0.1:24100" {
			httputil.Fail(c, 403, "请求来源未获授权")
			return
		}
		c.Next()
	}
}
