package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/karloscodes/cartridge"
	"gorm.io/gorm"

	"github.com/matteodante/miniform/internal/config"
	"github.com/matteodante/miniform/internal/forms"
)

type submissionPreview struct {
	forms.Submission
	DataJSONPreview string
}

func SubmissionList(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	filter := submissionFilter(ctx)
	filter.PerPage = 20
	result, err := forms.ListSubmissions(db, filter)
	if err != nil {
		var validation *forms.ValidationError
		if errors.As(err, &validation) {
			return ctx.Status(http.StatusBadRequest).SendString(validation.Message)
		}
		return cartridge.NewError(http.StatusInternalServerError)
	}
	summary, err := forms.GetInboxSummary(db, time.Now())
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}

	previews := make([]submissionPreview, len(result.Items))
	for i := range result.Items {
		previews[i] = submissionPreview{Submission: result.Items[i], DataJSONPreview: previewJSON(result.Items[i].DataJSON)}
	}
	return renderPage(ctx, "Inbox", "admin/submissions/index/content", cartridge.Map{
		"Submissions": previews, "Endpoints": summary.Forms,
		"EndpointCount": summary.FormCount, "EntriesLast24h": summary.EntriesLast24,
		"Page": result.Page, "NextPage": result.Page + 1, "PrevPage": result.Page - 1,
		"TotalPages": result.TotalPages, "TotalCount": result.TotalCount,
		"HasNext": result.Page < result.TotalPages, "HasPrev": result.Page > 1,
		"FormID": ctx.Query("form_id"), "Range": filter.Range, "Search": filter.Query,
		"ExportURL": submissionExportURL(filter),
	})
}

func SubmissionExportCSV(ctx *cartridge.Context) error {
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}

	var output bytes.Buffer
	count, err := forms.ExportSubmissionsCSV(db, submissionFilter(ctx), &output)
	if err != nil {
		var validation *forms.ValidationError
		if errors.As(err, &validation) {
			return ctx.Status(http.StatusBadRequest).SendString(validation.Message)
		}
		ctx.Logger.Error("export submissions to CSV", slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}

	filename := "miniform-submissions-" + time.Now().UTC().Format("20060102-150405") + ".csv"
	ctx.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	ctx.Set("Content-Type", "text/csv; charset=utf-8")
	ctx.Set("Cache-Control", "no-store")
	ctx.Set("X-Miniform-Export-Count", strconv.Itoa(count))
	return ctx.Send(output.Bytes())
}

func submissionFilter(ctx *cartridge.Context) forms.SubmissionFilter {
	page, _ := strconv.Atoi(ctx.Query("page", "1"))
	formID, _ := strconv.ParseUint(ctx.Query("form_id"), 10, 32)
	return forms.SubmissionFilter{
		FormID: uint(formID),
		Range:  strings.TrimSpace(ctx.Query("range")),
		Query:  strings.TrimSpace(ctx.Query("q")),
		Page:   page,
	}
}

func submissionExportURL(filter forms.SubmissionFilter) string {
	query := url.Values{}
	if filter.FormID > 0 {
		query.Set("form_id", strconv.FormatUint(uint64(filter.FormID), 10))
	}
	if filter.Range != "" {
		query.Set("range", filter.Range)
	}
	if filter.Query != "" {
		query.Set("q", filter.Query)
	}
	if encoded := query.Encode(); encoded != "" {
		return "/admin/submissions/export.csv?" + encoded
	}
	return "/admin/submissions/export.csv"
}

func AdminSubmissionShow(ctx *cartridge.Context) error {
	id, err := requestedID(ctx)
	if err != nil {
		return err
	}
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	submission, err := forms.GetSubmissionByID(db, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cartridge.NewError(http.StatusNotFound)
	}
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	return renderPage(ctx, "Inbox entry", "admin/submissions/show/content", cartridge.Map{
		"Submission": submission, "JSON": prettyJSON(submission.DataJSON), "HasFiles": len(submission.Files) != 0,
	})
}

func AdminSubmissionFileDownload(ctx *cartridge.Context, cfg *config.Config) error {
	submissionID, err := requestedID(ctx)
	if err != nil {
		return err
	}
	fileID, err := paramID(ctx, "file_id")
	if err != nil {
		return err
	}
	db, err := requestDB(ctx)
	if err != nil {
		return err
	}
	file, err := forms.GetSubmissionFile(db, submissionID, fileID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cartridge.NewError(http.StatusNotFound)
	}
	if err != nil {
		return cartridge.NewError(http.StatusInternalServerError)
	}
	source, err := forms.OpenSubmissionFile(cfg.DataDirectory, file)
	if errors.Is(err, fs.ErrNotExist) {
		return cartridge.NewError(http.StatusNotFound)
	}
	if err != nil {
		ctx.Logger.Error("open submission file", slog.Uint64("file_id", uint64(file.ID)), slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}
	info, err := source.Stat()
	if err != nil {
		_ = source.Close()
		ctx.Logger.Error("stat submission file", slog.Uint64("file_id", uint64(file.ID)), slog.Any("error", err))
		return cartridge.NewError(http.StatusInternalServerError)
	}

	contentType := file.ContentType
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(file.Filename))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	ctx.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Filename}))
	ctx.Set("Content-Type", contentType)
	return sendDownload(ctx, source, info)
}

func sendDownload(ctx *cartridge.Context, source *os.File, info os.FileInfo) error {
	defer func() { _ = source.Close() }()
	http.ServeContent(ctx.Response(), ctx.Request(), info.Name(), info.ModTime(), source)
	return nil
}

func previewJSON(raw string) string {
	text := strings.ReplaceAll(raw, "\n", " ")
	if utf8.RuneCountInString(text) <= 100 {
		return text
	}
	runes := []rune(text)
	return string(runes[:100]) + "..."
}

func prettyJSON(raw string) string {
	var output bytes.Buffer
	if json.Indent(&output, []byte(raw), "", "  ") == nil {
		return output.String()
	}
	return raw
}

func paramID(ctx *cartridge.Context, name string) (uint, error) {
	id, err := strconv.ParseUint(ctx.Params(name), 10, 32)
	if err != nil || id == 0 {
		return 0, cartridge.NewError(http.StatusNotFound)
	}
	return uint(id), nil
}
