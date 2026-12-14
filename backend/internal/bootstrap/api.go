package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/c926694/Forgedata/backend/internal/middleware"
	"github.com/c926694/Forgedata/backend/internal/modules/catalog"
	"github.com/c926694/Forgedata/backend/internal/modules/development"
	"github.com/c926694/Forgedata/backend/internal/modules/identity"
	"github.com/c926694/Forgedata/backend/internal/modules/mcp"
	"github.com/c926694/Forgedata/backend/internal/modules/workbench"
	"github.com/c926694/Forgedata/backend/internal/modules/workspace"
	"github.com/c926694/Forgedata/backend/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/sync/errgroup"
)

func (a *App) Router() *gin.Engine {
	r := gin.New()
	r.ContextWithFallback = true
	r.Use(gin.Recovery())
	_ = r.SetTrustedProxies(nil)

	r.GET("/metrics", gin.WrapH(promhttp.Handler()))
	r.GET("/health", func(c *gin.Context) {
		if !httputil.HandleError(c, a.DB.App.PingContext(c.Request.Context())) {
			c.JSON(200, gin.H{"status": "ok"})
		}
	})

	api := r.Group("/api", middleware.OriginGuard())
	idHandler := identity.NewHandler(a.Modules.Identity)
	identity.RegisterPublicRoutes(api, idHandler)

	api.Use(middleware.Authenticate(a.Modules.Identity))
	identity.RegisterAuthenticatedRoutes(api, idHandler)

	api.Use(middleware.Authorize())
	admin := middleware.RequireAdmin()

	identity.RegisterAuthorizedRoutes(api, idHandler, admin)
	workspace.RegisterRoutes(api, workspace.NewHandler(a.Modules.Workspace), admin)
	catalog.RegisterRoutes(api, catalog.NewHandler(a.Modules.Catalog), admin)
	workbench.RegisterRoutes(api, workbench.NewHandler(a.Modules.Workbench))
	development.RegisterRoutes(api, development.NewHandler(a.Modules.Development), admin)
	mcp.RegisterRoutes(api, mcp.NewHandler(a.Modules.MCP))

	return r
}

func (a *App) RunAPI(ctx context.Context) error {
	if err := a.Modules.Identity.Bootstrap(ctx); err != nil {
		return fmt.Errorf("初始化管理员账号: %w", err)
	}
	listener, err := net.Listen("tcp", a.Config.HTTPAddr)
	if err != nil {
		return fmt.Errorf("监听 HTTP 地址 %q: %w", a.Config.HTTPAddr, err)
	}
	defer listener.Close()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := &http.Server{
		Handler:           a.Router(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return runCtx },
	}
	group, groupCtx := errgroup.WithContext(runCtx)
	group.Go(func() error {
		defer cancel()
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	})
	group.Go(func() error {
		<-groupCtx.Done()
		shutdownCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return errors.Join(err, server.Close())
		}
		return nil
	})
	a.Logger.Info("API 服务已启动", "addr", listener.Addr().String())
	return group.Wait()
}
