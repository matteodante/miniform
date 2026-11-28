package internal

import (
	"net/http"
	"time"

	"github.com/karloscodes/cartridge"
	"github.com/karloscodes/cartridge/middleware"

	"github.com/matteodante/miniform/internal/config"
	handlers "github.com/matteodante/miniform/internal/http"
	miniformserver "github.com/matteodante/miniform/internal/server"
)

type endpoint struct {
	post    bool
	path    string
	handler cartridge.HandlerFunc
}

func MountRoutes(server *cartridge.Server, cfg *config.Config) {
	server.Use(miniformserver.RequireUncompressedBody)
	mountUtilityRoutes(server, cfg)
	mountPublicSubmission(server, cfg)
	mountLogin(server, cfg)
	mountAdmin(server, cfg)
}

func mountUtilityRoutes(server *cartridge.Server, cfg *config.Config) {
	health := func(ctx *cartridge.Context) error {
		db, err := ctx.DBManager.Connect()
		if err != nil {
			ctx.Logger.Warn("health check database unavailable", "error", err)
			return ctx.Status(http.StatusServiceUnavailable).JSON(cartridge.Map{"status": "unavailable"})
		}
		var ready int
		if err := db.WithContext(ctx.Context()).Raw("SELECT 1").Scan(&ready).Error; err != nil || ready != 1 {
			ctx.Logger.Warn("health check database not ready", "error", err)
			return ctx.Status(http.StatusServiceUnavailable).JSON(cartridge.Map{"status": "unavailable"})
		}
		return ctx.JSON(cartridge.Map{"status": "ok"})
	}
	server.Get("/_health", health)
	server.Head("/_health", health)
	favicon := func(ctx *cartridge.Context) error {
		return ctx.Redirect("/assets/mark.svg", http.StatusPermanentRedirect)
	}
	server.Get("/favicon.ico", favicon)
	server.Head("/favicon.ico", favicon)
	server.Get("/", func(ctx *cartridge.Context) error { return ctx.Redirect("/admin/submissions") })
	if cfg.IsDevelopment() || cfg.IsTest() {
		server.Get("/_demo", handlers.DemoContactForm)
	}
}

func mountPublicSubmission(server *cartridge.Server, cfg *config.Config) {
	limitReached := func(ctx *cartridge.Context) error {
		return ctx.Status(http.StatusTooManyRequests).JSON(cartridge.Map{
			"ok": false, "error": "rate limit exceeded",
		})
	}
	skipLimit := func(ctx *cartridge.Context) bool {
		return cfg.IsDevelopment() || cfg.IsTest() || ctx.Method() == http.MethodOptions
	}
	public := &cartridge.RouteConfig{
		EnableSecFetchSite: cartridge.Bool(false),
		EnableCORS:         true,
		CORSConfig: &cartridge.CORSConfig{
			AllowOrigins: "*", AllowMethods: "POST,OPTIONS",
			AllowHeaders: "Content-Type",
		},
		CustomMiddleware: []cartridge.HandlerFunc{
			middleware.RateLimiter(middleware.WithMax(cfg.PublicGlobalRateLimit), middleware.WithDuration(time.Minute),
				middleware.WithKeyGenerator(func(*cartridge.Context) string { return "public-submissions" }),
				middleware.WithLimitReached(limitReached), middleware.WithSkip(skipLimit)),
			middleware.RateLimiter(middleware.WithMax(30), middleware.WithDuration(time.Minute),
				middleware.WithKeyGenerator(func(ctx *cartridge.Context) string { return miniformserver.ClientIP(ctx, cfg.ProxyMode()) }),
				middleware.WithLimitReached(limitReached), middleware.WithSkip(skipLimit)),
		},
	}
	server.Post("/forms/:slug/submit", func(ctx *cartridge.Context) error {
		return handlers.PublicFormSubmission(ctx, cfg)
	}, public)
	server.Options("/forms/:slug/submit", func(ctx *cartridge.Context) error {
		return ctx.SendStatus(http.StatusNoContent)
	}, public)
}

func mountLogin(server *cartridge.Server, cfg *config.Config) {
	server.Get("/admin/login", handlers.AdminLoginPage)
	loginLimitReached := func(ctx *cartridge.Context) error {
		return ctx.Status(http.StatusTooManyRequests).Render("layouts/base", miniformserver.TemplateSecurity(ctx, cartridge.Map{
			"Title": "Sign in", "Error": "Too many login attempts. Please try again in a minute.",
			"HideHeaderActions": true, "ContentView": "admin/login/content",
		}), "")
	}
	skipLimit := func(*cartridge.Context) bool { return cfg.IsDevelopment() || cfg.IsTest() }
	globalLoginLimiter := middleware.RateLimiter(middleware.WithMax(30), middleware.WithDuration(time.Minute),
		middleware.WithKeyGenerator(func(*cartridge.Context) string { return "admin-login" }),
		middleware.WithLimitReached(loginLimitReached), middleware.WithSkip(skipLimit))
	loginLimiter := middleware.RateLimiter(middleware.WithMax(5), middleware.WithDuration(time.Minute),
		middleware.WithKeyGenerator(func(ctx *cartridge.Context) string { return miniformserver.ClientIP(ctx, cfg.ProxyMode()) }),
		middleware.WithLimitReached(loginLimitReached), middleware.WithSkip(skipLimit))
	server.Post("/admin/login", func(ctx *cartridge.Context) error { return handlers.AdminLoginSubmit(ctx, cfg) }, &cartridge.RouteConfig{
		EnableSecFetchSite: cartridge.Bool(false),
		CustomMiddleware:   []cartridge.HandlerFunc{globalLoginLimiter, loginLimiter},
	})
}

func mountAdmin(server *cartridge.Server, cfg *config.Config) {
	requireSession := handlers.RequireSession(server.Session(), server.GetDBManager(), cfg)
	requirePasswordChanged := handlers.RequirePasswordChanged(server.Session(), server.GetDBManager())
	authenticated := &cartridge.RouteConfig{CustomMiddleware: []cartridge.HandlerFunc{requireSession, requirePasswordChanged}}
	passwordSetup := &cartridge.RouteConfig{CustomMiddleware: []cartridge.HandlerFunc{requireSession}}

	server.Post("/admin/logout", func(ctx *cartridge.Context) error { return handlers.AdminLogout(ctx, cfg) }, passwordSetup)
	server.Get("/admin/settings", handlers.AdminSettingsPage, passwordSetup)
	server.Post("/admin/settings/password", handlers.AdminSettingsUpdatePassword, passwordSetup)
	registerEndpoints(server, authenticated, []endpoint{
		{false, "/admin", redirectTo("/admin/submissions")},
		{false, "/admin/forms", handlers.AdminFormsIndex},
		{false, "/admin/forms/new", handlers.AdminFormsNew},
		{true, "/admin/forms", handlers.AdminFormsCreate},
		{false, "/admin/forms/:id", handlers.AdminFormShow},
		{false, "/admin/forms/:id/edit", handlers.AdminFormsEdit},
		{true, "/admin/forms/:id", handlers.AdminFormsUpdate},
		{false, "/admin/forms/:id/emails/new", handlers.AdminFormEmailNew},
		{true, "/admin/forms/:id/emails", handlers.AdminFormEmailCreate},
		{true, "/admin/forms/:id/emails/preview", handlers.AdminFormEmailPreview},
		{false, "/admin/forms/:id/emails/:delivery_id/edit", handlers.AdminFormEmailEdit},
		{true, "/admin/forms/:id/emails/:delivery_id", handlers.AdminFormEmailUpdate},
		{true, "/admin/forms/:id/emails/:delivery_id/delete", handlers.AdminFormEmailDelete},
		{false, "/admin/submissions", handlers.SubmissionList},
		{false, "/admin/submissions/export.csv", handlers.SubmissionExportCSV},
		{false, "/admin/submissions/:id", handlers.AdminSubmissionShow},
		{false, "/admin/submissions/:id/files/:file_id", func(ctx *cartridge.Context) error {
			return handlers.AdminSubmissionFileDownload(ctx, cfg)
		}},
		{true, "/admin/settings/email", handlers.AdminSettingsUpdateEmail},
		{false, "/admin/settings/mailers", handlers.MailerProfileList},
		{false, "/admin/settings/mailers/new", handlers.MailerProfileNew},
		{true, "/admin/settings/mailers", handlers.MailerProfileCreate},
		{false, "/admin/settings/mailers/:id", handlers.MailerProfileShow},
		{false, "/admin/settings/mailers/:id/edit", handlers.MailerProfileEdit},
		{true, "/admin/settings/mailers/:id", handlers.MailerProfileUpdate},
		{true, "/admin/settings/mailers/:id/delete", handlers.MailerProfileDelete},
		{false, "/admin/settings/captcha", handlers.CaptchaProfileList},
		{false, "/admin/settings/captcha/new", handlers.CaptchaProfileNew},
		{true, "/admin/settings/captcha", handlers.CaptchaProfileCreate},
		{false, "/admin/settings/captcha/:id", handlers.CaptchaProfileShow},
		{false, "/admin/settings/captcha/:id/edit", handlers.CaptchaProfileEdit},
		{true, "/admin/settings/captcha/:id", handlers.CaptchaProfileUpdate},
		{true, "/admin/settings/captcha/:id/delete", handlers.CaptchaProfileDelete},
	})
}

func registerEndpoints(server *cartridge.Server, cfg *cartridge.RouteConfig, endpoints []endpoint) {
	for _, route := range endpoints {
		if route.post {
			server.Post(route.path, route.handler, cfg)
		} else {
			server.Get(route.path, route.handler, cfg)
		}
	}
}

func redirectTo(path string) cartridge.HandlerFunc {
	return func(ctx *cartridge.Context) error { return ctx.Redirect(path) }
}
