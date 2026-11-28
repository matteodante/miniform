package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/template/html/v2"
	"github.com/karloscodes/cartridge"
	cartridgeconfig "github.com/karloscodes/cartridge/config"
	cartridgetestsupport "github.com/karloscodes/cartridge/testsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appconfig "github.com/matteodante/miniform/internal/config"
	"github.com/matteodante/miniform/web"
)

func TestErrorHandler(t *testing.T) {
	t.Run("hides unexpected errors in production JSON", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := cartridgetestsupport.NewTestServer(t, cartridgetestsupport.TestServerOptions{
			ServerConfig: &cartridge.ServerConfig{ErrorHandler: ErrorHandler(logger, cfg)},
		}).Server
		app.Get("/failure", func(*cartridge.Context) error {
			return errors.New("database password leaked")
		})

		req := httptest.NewRequestWithContext(t.Context(), "GET", "/failure", nil)
		req.Header.Set("Accept", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Equal(t, "Internal Server Error", body["message"])
		assert.NotContains(t, body["message"], "database password")
	})

	t.Run("preserves HTTP status and public message", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := cartridgetestsupport.NewTestServer(t, cartridgetestsupport.TestServerOptions{
			ServerConfig: &cartridge.ServerConfig{ErrorHandler: ErrorHandler(logger, cfg)},
		}).Server
		app.Get("/missing", func(*cartridge.Context) error {
			return cartridge.NewError(http.StatusNotFound)
		})

		req := httptest.NewRequestWithContext(t.Context(), "GET", "/missing", nil)
		req.Header.Set("Accept", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, 404, resp.StatusCode)
		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Equal(t, "Not Found", body["message"])
	})

	t.Run("normalizes public submission handler failures", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := cartridgetestsupport.NewTestServer(t, cartridgetestsupport.TestServerOptions{
			ServerConfig: &cartridge.ServerConfig{ErrorHandler: ErrorHandler(logger, cfg)},
		}).Server
		app.Post("/forms/:slug/submit", func(*cartridge.Context) error {
			return errors.New("database password leaked")
		})

		req := httptest.NewRequestWithContext(t.Context(), "POST", "/forms/contact/submit", nil)
		req.Header.Set("Accept", "text/html")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Equal(t, false, body["ok"])
		assert.Equal(t, "Internal Server Error", body["error"])
		assert.NotContains(t, body["error"], "database password")
	})

	t.Run("normalizes public submission middleware failures", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := cartridgetestsupport.NewTestServer(t, cartridgetestsupport.TestServerOptions{
			ServerConfig: &cartridge.ServerConfig{ErrorHandler: ErrorHandler(logger, cfg)},
		}).Server
		app.Use(func(ctx *cartridge.Context) error {
			if ctx.Method() == http.MethodPost && ctx.Request().Pattern == "POST /forms/{slug}/submit" {
				return cartridge.NewError(http.StatusRequestEntityTooLarge)
			}
			return ctx.Next()
		})
		app.Post("/forms/:slug/submit", func(ctx *cartridge.Context) error { return ctx.SendStatus(http.StatusNoContent) })

		req := httptest.NewRequestWithContext(t.Context(), "POST", "/forms/contact/submit", nil)
		req.Header.Set("Accept", "text/html")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
		var body map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		assert.Equal(t, false, body["ok"])
		assert.Equal(t, "Request Entity Too Large", body["error"])
	})

	t.Run("prefers HTML for a browser navigation accept header", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := errorTestApp(t, logger, cfg)
		app.Get("/missing", func(*cartridge.Context) error { return cartridge.NewError(http.StatusNotFound) })

		req := httptest.NewRequestWithContext(t.Context(), "GET", "/missing", nil)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, 404, resp.StatusCode)
		assert.Equal(t, "text/html; charset=utf-8", resp.Header.Get("Content-Type"))
		assert.Equal(t, "Accept", resp.Header.Get("Vary"))
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "<!DOCTYPE html>")
		assert.Contains(t, string(body), ">404</div>")
		assert.Contains(t, string(body), ">Not Found</h1>")
		assert.Contains(t, string(body), `href="/admin/submissions"`)
		assert.NotContains(t, string(body), "Error: 404")
	})

	t.Run("redirects an HTMX 404 to a working page", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := errorTestApp(t, logger, cfg)
		app.Get("/missing", func(*cartridge.Context) error { return cartridge.NewError(http.StatusNotFound) })

		req := httptest.NewRequestWithContext(t.Context(), "GET", "/missing", nil)
		req.Header.Set("Accept", "text/html")
		req.Header.Set("HX-Request", "true")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, 404, resp.StatusCode)
		assert.Equal(t, "/admin/submissions", resp.Header.Get("HX-Redirect"))
	})

	t.Run("renders an HTMX 500 page for the client lifecycle to swap", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		app := errorTestApp(t, logger, cfg)
		app.Get("/failure", func(*cartridge.Context) error { return errors.New("database unavailable") })

		req := httptest.NewRequestWithContext(t.Context(), "GET", "/failure", nil)
		req.Header.Set("Accept", "text/html")
		req.Header.Set("HX-Request", "true")
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, 500, resp.StatusCode)
		assert.Empty(t, resp.Header.Get("HX-Redirect"))
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), "The request could not be completed")
	})
}

func errorTestApp(t *testing.T, logger *slog.Logger, cfg *appconfig.Config) *cartridge.Server {
	t.Helper()
	engine := html.NewFileSystem(http.FS(web.Templates), ".html")
	engine.AddFunc("render", func(name string, data any) (template.HTML, error) {
		if !engine.Loaded {
			if err := engine.Load(); err != nil {
				return "", err
			}
		}
		view := engine.Templates.Lookup(name)
		if view == nil {
			return "", fmt.Errorf("template %q not found", name)
		}
		var output bytes.Buffer
		if err := view.Execute(&output, data); err != nil {
			return "", err
		}
		return template.HTML(output.String()), nil // #nosec G203 -- already rendered by html/template.
	})
	for name, function := range TemplateFuncs() {
		engine.AddFunc(name, function)
	}
	return cartridgetestsupport.NewTestServer(t, cartridgetestsupport.TestServerOptions{
		ServerConfig: &cartridge.ServerConfig{ViewsEngine: engine, ErrorHandler: ErrorHandler(logger, cfg)},
	}).Server
}

func TestTemplateFuncs(t *testing.T) {
	funcs := TemplateFuncs()
	timestamp := time.Date(2026, time.July, 16, 16, 30, 0, 123456789, time.FixedZone("CEST", 2*60*60))

	t.Run("serializes timestamps as RFC3339 UTC", func(t *testing.T) {
		format := funcs["timeRFC3339"].(func(any) string)

		assert.Equal(t, "2026-07-16T14:30:00.123456789Z", format(timestamp))
		assert.Equal(t, "2026-07-16T14:30:00.123456789Z", format(&timestamp))
	})

	t.Run("formats UTC fallbacks", func(t *testing.T) {
		format := funcs["formatUTC"].(func(any, string) string)

		assert.Equal(t, "16 Jul 2026 14:30 UTC", format(timestamp, "02 Jan 2006 15:04 UTC"))
		assert.Empty(t, format((*time.Time)(nil), time.RFC3339))
	})
}

func TestClientIP(t *testing.T) {
	t.Run("uses only the address appended by the trusted Matcha proxy", func(t *testing.T) {
		assert.Equal(t, "203.0.113.7", clientIP("172.18.0.2", "198.51.100.10, 203.0.113.7", "", appconfig.ProxyMatcha))
	})

	t.Run("ignores forwarding headers outside Matcha", func(t *testing.T) {
		assert.Equal(t, "172.18.0.2", clientIP("172.18.0.2", "198.51.100.10", "203.0.113.8", appconfig.ProxyDirect))
	})

	t.Run("falls back to the socket address when the appended value is invalid", func(t *testing.T) {
		assert.Equal(t, "172.18.0.2", clientIP("172.18.0.2", "198.51.100.10, invalid", "", appconfig.ProxyMatcha))
	})

	t.Run("uses Railway X-Real-IP only in Railway mode", func(t *testing.T) {
		assert.Equal(t, "203.0.113.8", clientIP("172.18.0.2", "198.51.100.10", "203.0.113.8", appconfig.ProxyRailway))
		assert.Equal(t, "172.18.0.2", clientIP("172.18.0.2", "", "invalid", appconfig.ProxyRailway))
	})
}

func TestSecurityHeaders(t *testing.T) {
	t.Run("adds browser defenses and a matching template nonce", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Production}}
		app := cartridgetestsupport.NewTestServer(t).Server
		app.Use(SecurityHeaders(cfg))
		app.Get("/admin/settings", func(ctx *cartridge.Context) error {
			return ctx.JSON(TemplateSecurity(ctx, cartridge.Map{}))
		})

		response, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin/settings", nil))
		require.NoError(t, err)
		defer response.Body.Close()

		var body map[string]string
		require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
		nonce := body["CSPNonce"]
		assert.NotEmpty(t, nonce)
		assert.Contains(t, response.Header.Get("Content-Security-Policy"), "'nonce-"+nonce+"'")
		assert.Contains(t, response.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'")
		assert.NotContains(t, response.Header.Get("Content-Security-Policy"), "http://localhost:8400")
		assert.Equal(t, "max-age=31536000", response.Header.Get("Strict-Transport-Security"))
		assert.Equal(t, "no-store", response.Header.Get("Cache-Control"))
		assert.Equal(t, "nosniff", response.Header.Get("X-Content-Type-Options"))
		assert.Equal(t, "DENY", response.Header.Get("X-Frame-Options"))
	})

	t.Run("does not advertise HSTS without production HTTPS", func(t *testing.T) {
		cfg := &appconfig.Config{Config: &cartridgeconfig.Config{Environment: cartridgeconfig.Development}}
		app := cartridgetestsupport.NewTestServer(t).Server
		app.Use(SecurityHeaders(cfg))
		app.Get("/", func(ctx *cartridge.Context) error { return ctx.SendStatus(http.StatusNoContent) })

		response, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		require.NoError(t, err)
		defer response.Body.Close()

		assert.Empty(t, response.Header.Get("Strict-Transport-Security"))
		assert.Contains(t, response.Header.Get("Content-Security-Policy"), "script-src 'self'")
		assert.Contains(t, response.Header.Get("Content-Security-Policy"), "connect-src 'self' https://challenges.cloudflare.com http://localhost:8400")
	})
}
