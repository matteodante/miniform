package http

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/karloscodes/cartridge"
	"gorm.io/gorm"

	"github.com/matteodante/miniform/internal/forms"
	"github.com/matteodante/miniform/internal/integrations"
)

func CaptchaProfileList(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	profiles, err := integrations.ListCaptchaProfiles(db)
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return renderPage(ctx, "Safeguards", "admin/captcha/index/content", cartridge.Map{"Profiles": profiles})
}

func CaptchaProfileNew(ctx *cartridge.Context) error {
	return renderPage(ctx, "New safeguard", "admin/captcha/new/content", nil)
}

func CaptchaProfileCreate(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	params := captchaParams(ctx)
	_, err = integrations.CreateCaptchaProfile(ctx.Logger, db, params)
	if err != nil {
		var validation *integrations.ValidationError
		if errors.As(err, &validation) {
			return renderCaptchaEditor(ctx, captchaProfileDraft(0, params), integrationMessage(err))
		}
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return ctx.Redirect("/admin/settings/captcha")
}

func CaptchaProfileShow(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	profile, err := requestedCaptcha(ctx, db)
	if err != nil {
		return err
	}
	usage, err := forms.CaptchaProfileUsage(db, profile.ID)
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return renderCaptchaProfile(ctx, profile, usage, "")
}

func renderCaptchaProfile(ctx *cartridge.Context, profile *integrations.CaptchaProfile, usage int64, message string) error {
	return renderPage(ctx, "Safeguard: "+profile.Name, "admin/captcha/show/content", cartridge.Map{
		"Profile": profile, "UsageCount": usage, "Error": message,
	})
}

func CaptchaProfileEdit(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	profile, err := requestedCaptcha(ctx, db)
	if err != nil {
		return err
	}
	return renderCaptchaEditor(ctx, profile, "")
}

func CaptchaProfileUpdate(ctx *cartridge.Context) error {
	id, err := requestedID(ctx)
	if err != nil {
		return err
	}
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	current, err := integrations.GetCaptchaProfileByID(db, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cartridge.NewError(http.StatusNotFound)
	}
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	params := captchaParams(ctx)
	if strings.TrimSpace(params.SecretKey) == "" {
		params.SecretKey = current.SecretKey
	}
	profile, err := integrations.UpdateCaptchaProfile(ctx.Logger, db, id, params)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return cartridge.NewError(http.StatusNotFound)
		}
		var validation *integrations.ValidationError
		if errors.As(err, &validation) {
			return renderCaptchaEditor(ctx, captchaProfileDraft(id, params), integrationMessage(err))
		}
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return ctx.Redirect(fmt.Sprintf("/admin/settings/captcha/%d", profile.ID))
}

func CaptchaProfileDelete(ctx *cartridge.Context) error {
	id, err := requestedID(ctx)
	if err != nil {
		return err
	}
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	usage, err := forms.CaptchaProfileUsage(db, id)
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	if usage != 0 {
		return renderCaptchaDeleteConflict(ctx, db, id)
	}
	if err := integrations.DeleteCaptchaProfile(ctx.Logger, db, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return cartridge.NewError(http.StatusNotFound)
		}
		if errors.Is(err, integrations.ErrProfileInUse) {
			return renderCaptchaDeleteConflict(ctx, db, id)
		}
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return ctx.Redirect("/admin/settings/captcha")
}

func renderCaptchaDeleteConflict(ctx *cartridge.Context, db *gorm.DB, id uint) error {
	profile, err := integrations.GetCaptchaProfileByID(db, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cartridge.NewError(http.StatusNotFound)
	}
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	usage, err := forms.CaptchaProfileUsage(db, id)
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	ctx.Status(http.StatusBadRequest)
	return renderCaptchaProfile(ctx, profile, usage, "Cannot delete profile: it is being used by forms")
}

func captchaParams(ctx *cartridge.Context) integrations.CaptchaProfileParams {
	return integrations.CaptchaProfileParams{
		Name: ctx.FormValue("name"), SiteKey: ctx.FormValue("site_key"), SecretKey: ctx.FormValue("secret_key"),
	}
}

func requestedCaptcha(ctx *cartridge.Context, db *gorm.DB) (*integrations.CaptchaProfile, error) {
	id, err := requestedID(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := integrations.GetCaptchaProfileByID(db, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, cartridge.NewError(http.StatusNotFound)
	}
	if err != nil {
		return nil, cartridge.NewError(http.StatusInternalServerError)
	}
	return profile, nil
}

func renderCaptchaEditor(ctx *cartridge.Context, profile *integrations.CaptchaProfile, message string) error {
	title := "New safeguard"
	isEdit := profile != nil && profile.ID != 0
	if isEdit {
		title = "Edit safeguard"
	}
	return renderPage(ctx, title, "admin/captcha/new/content", cartridge.Map{
		"Profile": profile, "Error": message, "IsEdit": isEdit,
	})
}

func captchaProfileDraft(id uint, params integrations.CaptchaProfileParams) *integrations.CaptchaProfile {
	return &integrations.CaptchaProfile{
		ID: id, Name: params.Name, SiteKey: params.SiteKey,
	}
}
