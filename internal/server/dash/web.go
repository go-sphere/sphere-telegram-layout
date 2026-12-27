package dash

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-sphere/httpx"
	dashv1 "github.com/go-sphere/sphere-telegram-layout/api/dash/v1"
	sharedv1 "github.com/go-sphere/sphere-telegram-layout/api/shared/v1"
	"github.com/go-sphere/sphere-telegram-layout/internal/pkg/httpsrv"
	"github.com/go-sphere/sphere-telegram-layout/internal/service/dash"
	"github.com/go-sphere/sphere-telegram-layout/internal/service/shared"
	"github.com/go-sphere/sphere/server/auth/acl"
	"github.com/go-sphere/sphere/server/auth/authorizer"
	"github.com/go-sphere/sphere/server/auth/jwtauth"
	"github.com/go-sphere/sphere/server/httpz"
	"github.com/go-sphere/sphere/server/middleware/auth"
	"github.com/go-sphere/sphere/server/middleware/ratelimiter"
	"github.com/go-sphere/sphere/server/middleware/selector"
	"github.com/go-sphere/sphere/storage/fileserver"
)

type Web struct {
	config     Config
	acl        *acl.ACL
	engine     httpx.Engine
	service    *dash.Service
	sharedSvc  *shared.Service
	fileServer *fileserver.FileServer
}

func NewWebServer(conf Config, fileServer *fileserver.FileServer, service *dash.Service) *Web {
	return &Web{
		config:     conf,
		acl:        acl.NewACL(),
		engine:     httpsrv.NewServer("dash", conf.HTTP.Address, conf.HTTP.WithUploadDefaults()),
		service:    service,
		sharedSvc:  shared.NewService(fileServer, "dash"),
		fileServer: fileServer,
	}
}

func (w *Web) Identifier() string {
	return "dash"
}

func (w *Web) Start(ctx context.Context) error {
	jwtAuthorizer := jwtauth.NewJwtAuth[jwtauth.RBACClaims[int64]](w.config.AuthJWT)
	jwtRefresher := jwtauth.NewJwtAuth[jwtauth.RBACClaims[int64]](w.config.RefreshJWT)

	authMiddleware := auth.NewAuthMiddleware(
		authorizer.ParserFunc[int64, jwtauth.RBACClaims[int64]](w.service.Authenticate),
		auth.WithLoader(func(ctx httpx.Context) (string, error) {
			// API clients send the Authorization header; browser requests that
			// cannot set headers (page navigations, <img>, EventSource) fall
			// back to the auth cookie written at login/refresh.
			if header := strings.TrimSpace(ctx.Header(auth.AuthorizationHeader)); header != "" {
				return header, nil
			}
			// All of those are GET. On other methods the cookie would let a page
			// on another subdomain act as the admin: SameSite=Lax sends it there.
			if ctx.Method() != http.MethodGet {
				return "", nil
			}
			if cookie, err := ctx.Cookie(dash.AuthTokenCookieName); err == nil && cookie != "" {
				return strings.TrimSpace(cookie), nil
			}
			return "", nil
		}),
		auth.WithPrefixTransform(auth.AuthorizationPrefixBearer),
		auth.WithAbortOnError(true),
	)

	if err := httpsrv.UseCORS(w.engine, w.config.HTTP.Cors); err != nil {
		return err
	}

	// dashboard 静态资源
	// 1. 不设置 `embed_dash` 编译选项，使用默认的静态资源, 在配置中设置静态资源的绝对路径
	// 2. 设置 `embed_dash` 编译选项，使用内置的静态资源, 静态资源位置在 `assets/dash/dashboard` 目录下
	// 3. 由使用其他服务反代，设置API允许其跨域访问, 其中w.config.DashCors是一个配置项，用于配置允许跨域访问的域名,例如：https://dash.example.com
	w.RegisterDashStatic(w.engine.Group("/dash", cacheStatic))

	api := w.engine.Group("/")
	needAuthRoute := api.Group("/", authMiddleware)
	initDefaultRolesACL(w.acl)
	w.service.Init(jwtAuthorizer, jwtRefresher, w.acl)

	sharedv1.RegisterTestServiceHTTPServer(needAuthRoute, w.sharedSvc)

	// 文件上传下载路由, 上传使用一次性 `key` 鉴权, 下载无需鉴权
	// 挂在 /files 前缀下, 避免 catch-all 与 /api 静态路由冲突
	w.fileServer.RegisterFileUploader(api.Group("/files"))
	w.fileServer.RegisterFileDownloader(api.Group("/files"))

	authRoute := api.Group("/", NewSessionMetaData())
	// 根据元数据限定中间件作用范围
	rateLimiter := ratelimiter.NewRateLimiterByClientIP(time.Second, 5, time.Hour)
	authRoute.Use(
		selector.NewSelectorMiddleware(
			selector.MatchFunc(
				httpz.MatchOperation(
					authRoute.BasePath(),
					dashv1.EndpointsAuthService[:],
					dashv1.OperationAuthServiceLoginWithPassword,
					dashv1.OperationAuthServiceRefreshToken,
				),
			),
			rateLimiter,
		)...,
	)
	dashv1.RegisterAuthServiceHTTPServer(authRoute, w.service)

	// What every admin may do, also one without roles: their own account and
	// sessions, and uploads, which an avatar needs.
	accountRoute := needAuthRoute.Group("/", NewSessionMetaData())
	accountRoute.Use(
		selector.NewSelectorMiddleware(
			selector.MatchFunc(
				httpz.MatchOperation(
					accountRoute.BasePath(),
					dashv1.EndpointsAccountService[:],
					dashv1.OperationAccountServiceChangePassword,
				),
			),
			ratelimiter.NewRateLimiterByClientIP(time.Second, 5, time.Hour),
		)...,
	)
	dashv1.RegisterAccountServiceHTTPServer(accountRoute, w.service)
	dashv1.RegisterAdminSessionServiceHTTPServer(needAuthRoute, w.service)
	sharedv1.RegisterStorageServiceHTTPServer(needAuthRoute, w.sharedSvc)

	// Every management service requires its permission; a signed token alone is
	// not enough.
	dashv1.RegisterAdminServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionAdmins)), w.service)
	dashv1.RegisterSystemServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionSystem)), w.service)
	dashv1.RegisterKeyValueStoreServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionKeyValues)), w.service)

	return w.engine.Start()
}

func (w *Web) Stop(ctx context.Context) error {
	// Uploads still draining need the file server's token cache.
	stopErr := w.engine.Stop(ctx)
	if w.fileServer == nil {
		return stopErr
	}
	return errors.Join(stopErr, w.fileServer.Close())
}

func (w *Web) withPermission(resource string) httpx.Middleware {
	return auth.NewPermissionMiddleware[int64](resource, w.acl)
}

func initDefaultRolesACL(acl *acl.ACL) {
	for _, role := range dash.Roles() {
		for _, permission := range role.Permissions {
			acl.Allow(role.Name, permission)
		}
	}
}
