package middleware

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/c926694/Forgedata/backend/internal/pkg/authctx"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

const (
	CookieName = "forgedata_go"
	profileKey = "profile"
	princKey   = "principal"
)

// Authenticator 定义身份校验所需的会话与服务凭据读取接口。
type Authenticator interface {
	ProfileBySession(ctx context.Context, token string) (authctx.Profile, error)
	ProfileByServiceToken(ctx context.Context, tenant, token string) (authctx.Profile, error)
}

func Authenticate(auth Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok && c.FullPath() == "/api/mcp" {
			profile, err := auth.ProfileByServiceToken(c.Request.Context(), c.GetHeader("X-Tenant-ID"), token)
			if errors.Is(err, sql.ErrNoRows) {
				httputil.Fail(c, 401, "凭据无效")
				return
			}
			if httputil.HandleError(c, err) {
				return
			}
			c.Set(profileKey, profile)
			c.Next()
			return
		}
		token, err := c.Cookie(CookieName)
		if err != nil {
			httputil.Fail(c, 401, "请登录")
			return
		}
		profile, err := auth.ProfileBySession(c.Request.Context(), token)
		if errors.Is(err, sql.ErrNoRows) {
			httputil.Fail(c, 401, "登录已过期")
			return
		}
		if httputil.HandleError(c, err) {
			return
		}
		c.Set(profileKey, profile)
		c.Next()
	}
}

func Authorize() gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, err := Profile(c).Authorize(c.GetHeader("X-Tenant-ID"))
		if errors.Is(err, sql.ErrNoRows) {
			httputil.Fail(c, 403, "没有工作区权限")
			return
		}
		if httputil.HandleError(c, err) {
			return
		}
		c.Set(princKey, principal)
		c.Next()
	}
}

func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if Principal(c).Role != "admin" {
			httputil.Fail(c, 403, "需要管理员权限")
			return
		}
		c.Next()
	}
}

func Profile(c *gin.Context) authctx.Profile {
	return c.MustGet(profileKey).(authctx.Profile)
}

func Principal(c *gin.Context) authctx.Principal {
	return c.MustGet(princKey).(authctx.Principal)
}
