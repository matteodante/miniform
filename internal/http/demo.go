package http

import (
	"errors"
	"net/http"
	"strings"

	"github.com/karloscodes/cartridge"
	"gorm.io/gorm"

	"github.com/matteodante/miniform/internal/forms"
	miniformserver "github.com/matteodante/miniform/internal/server"
)

func DemoContactForm(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	slug := strings.TrimSpace(ctx.Query("slug", "contact"))
	form, err := forms.GetBySlug(db, slug)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ctx.Status(http.StatusNotFound).SendString("Demo endpoint not found. Run 'make demo' or pass an existing slug with ?slug=your-slug.")
	}
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return ctx.Render("demo", miniformserver.TemplateSecurity(ctx, cartridge.Map{
		"FormName": form.Name, "FormSlug": form.Slug, "FormToken": form.Token,
	}), "")
}
