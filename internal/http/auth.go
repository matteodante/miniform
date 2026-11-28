package http

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/karloscodes/cartridge"
	"gorm.io/gorm"

	"github.com/matteodante/miniform/internal/accounts"
	"github.com/matteodante/miniform/internal/config"
)

func RequireSession(session *cartridge.SessionManager, database cartridge.DBManager, cfg *config.Config) cartridge.HandlerFunc {
	return func(ctx *cartridge.Context) error {
		if !session.IsAuthenticated(ctx) {
			return browserRedirect(ctx, "/admin/login")
		}
		db, err := sessionDatabase(database)
		if err != nil {
			return err
		}
		token := ctx.Cookies(cfg.SessionCookieName())
		userID, ok := session.GetUserID(ctx)
		if !ok {
			return clearSessionAndRedirect(session, ctx)
		}
		user, err := accounts.FindByID(db.WithContext(ctx.Context()), userID)
		if errors.Is(err, accounts.ErrUserNotFound) {
			return clearSessionAndRedirect(session, ctx)
		}
		if err != nil {
			return cartridge.NewError(http.StatusInternalServerError)
		}
		active, err := accounts.IsSessionActive(db.WithContext(ctx.Context()), user.ID, token, time.Now())
		if err != nil {
			return cartridge.NewError(http.StatusInternalServerError)
		}
		if !active {
			return clearSessionAndRedirect(session, ctx)
		}
		return ctx.Next()
	}
}

func RequirePasswordChanged(session *cartridge.SessionManager, database cartridge.DBManager) cartridge.HandlerFunc {
	return func(ctx *cartridge.Context) error {
		userID, ok := session.GetUserID(ctx)
		if !ok {
			return browserRedirect(ctx, "/admin/login")
		}
		db, err := sessionDatabase(database)
		if err != nil {
			return err
		}
		user, err := accounts.FindByID(db.WithContext(ctx.Context()), userID)
		if errors.Is(err, accounts.ErrUserNotFound) {
			session.ClearSession(ctx)
			return browserRedirect(ctx, "/admin/login")
		}
		if err != nil {
			return cartridge.NewError(http.StatusInternalServerError)
		}
		if user.PasswordChangeRequired {
			return browserRedirect(ctx, "/admin/settings")
		}
		return ctx.Next()
	}
}

func sessionDatabase(database cartridge.DBManager) (*gorm.DB, error) {
	if database == nil {
		return nil, errors.New("session database manager is unavailable")
	}
	db, err := database.Connect()
	if err != nil {
		return nil, fmt.Errorf("connect session database: %w", err)
	}
	if db == nil {
		return nil, errors.New("connect session database: connection is unavailable")
	}
	return db, nil
}

func clearSessionAndRedirect(session *cartridge.SessionManager, ctx *cartridge.Context) error {
	session.ClearSession(ctx)
	return browserRedirect(ctx, "/admin/login")
}

func browserRedirect(ctx *cartridge.Context, location string) error {
	if ctx.Get("HX-Request") == "true" {
		ctx.Set("HX-Redirect", location)
		return ctx.SendStatus(http.StatusOK)
	}
	return ctx.Redirect(location)
}

func AdminLoginPage(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	return renderLogin(ctx, db, "")
}

func AdminLoginSubmit(ctx *cartridge.Context, cfg *config.Config) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	user, err := accounts.Authenticate(ctx.Logger, db, ctx.FormValue("email"), ctx.FormValue("password"))
	if err != nil {
		if errors.Is(err, accounts.ErrInvalidCredentials) || errors.Is(err, accounts.ErrMissingFields) {
			return renderLogin(ctx, db, "Invalid credentials")
		}
		ctx.Logger.Error("authenticate admin", slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}
	if ctx.Session == nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	if err := ctx.Session.SetSession(ctx, user.ID); err != nil {
		ctx.Logger.Error("start admin session", slog.Uint64("user_id", uint64(user.ID)), slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}
	response := http.Response{Header: ctx.Response().Header()}
	var token string
	for _, cookie := range response.Cookies() {
		if cookie.Name == cfg.SessionCookieName() {
			token = cookie.Value
		}
	}
	if token == "" {
		cancelIssuedSession(ctx, cfg.SessionCookieName())
		ctx.Logger.Error("read new admin session cookie")
		return cartridge.NewError(http.StatusInternalServerError)
	}
	expiresAt, err := accounts.SessionExpiresAt(token)
	if err != nil {
		cancelIssuedSession(ctx, cfg.SessionCookieName())
		ctx.Logger.Error("parse new admin session", slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}
	if err := accounts.RegisterSession(ctx.Logger, db, user, token, expiresAt); err != nil {
		cancelIssuedSession(ctx, cfg.SessionCookieName())
		if errors.Is(err, accounts.ErrInvalidCredentials) {
			return renderLogin(ctx, db, "Invalid credentials")
		}
		ctx.Logger.Error("register admin session", slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}
	if user.PasswordChangeRequired {
		return ctx.Redirect("/admin/settings")
	}
	return ctx.Redirect("/admin/submissions")
}

func cancelIssuedSession(ctx *cartridge.Context, name string) {
	ctx.Session.ClearSession(ctx)
	headers := ctx.Response().Header()
	cookies := headers.Values("Set-Cookie")
	headers.Del("Set-Cookie")
	for index, value := range cookies {
		cookie, err := http.ParseSetCookie(value)
		if err == nil && cookie.Name == name && index != len(cookies)-1 {
			continue
		}
		headers.Add("Set-Cookie", value)
	}
}

func AdminLogout(ctx *cartridge.Context, cfg *config.Config) error {
	if ctx.Session != nil {
		db, err := requestDB(ctx)
		if err != nil {
			return err
		}
		token := ctx.Cookies(cfg.SessionCookieName())
		if err := accounts.RevokeSession(ctx.Logger, db, token); err != nil {
			ctx.Logger.Error("revoke admin session", slog.Any("error", err))
			return cartridge.NewError(http.StatusInternalServerError)
		}
		ctx.Session.ClearSession(ctx)
	}
	return ctx.Redirect("/admin/login")
}

func renderLogin(ctx *cartridge.Context, db *gorm.DB, message string) error {
	return renderPage(ctx, "Sign in", "admin/login/content", cartridge.Map{
		"Error": message, "HideHeaderActions": true,
		"ShowTemporaryPasswordHelp": accounts.RequiresPasswordChange(db),
	})
}
