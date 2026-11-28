package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/karloscodes/cartridge"
	cartridgetestsupport "github.com/karloscodes/cartridge/testsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadStream(t *testing.T) {
	request := func(t *testing.T) *cartridge.Server {
		t.Helper()
		path := filepath.Join(t.TempDir(), "report.txt")
		require.NoError(t, os.WriteFile(path, []byte("0123456789"), 0o600))
		modified := time.Date(2026, time.July, 17, 8, 0, 0, 0, time.UTC)
		require.NoError(t, os.Chtimes(path, modified, modified))

		app := cartridgetestsupport.NewTestServer(t).Server
		app.Get("/download", func(ctx *cartridge.Context) error {
			source, err := os.Open(path)
			if err != nil {
				return err
			}
			info, err := source.Stat()
			if err != nil {
				_ = source.Close()
				return err
			}
			return sendDownload(ctx, source, info)
		})
		return app
	}

	t.Run("streams the complete file with metadata", func(t *testing.T) {
		app := request(t)
		response, err := app.Test(httptest.NewRequestWithContext(t.Context(), "GET", "/download", nil), -1)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, response.StatusCode)
		assert.Equal(t, "bytes", response.Header.Get("Accept-Ranges"))
		assert.NotEmpty(t, response.Header.Get("Last-Modified"))
		assert.Equal(t, "0123456789", string(body))
	})

	t.Run("serves a single byte range", func(t *testing.T) {
		app := request(t)
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/download", nil)
		req.Header.Set("Range", "bytes=2-5")
		response, err := app.Test(req, -1)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusPartialContent, response.StatusCode)
		assert.Equal(t, "bytes 2-5/10", response.Header.Get("Content-Range"))
		assert.Equal(t, "2345", string(body))
	})

	t.Run("rejects an unsatisfiable range", func(t *testing.T) {
		app := request(t)
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/download", nil)
		req.Header.Set("Range", "bytes=20-30")
		response, err := app.Test(req, -1)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		assert.Equal(t, http.StatusRequestedRangeNotSatisfiable, response.StatusCode)
		assert.Equal(t, "bytes */10", response.Header.Get("Content-Range"))
	})

	t.Run("caps a suffix range at the file size", func(t *testing.T) {
		app := request(t)
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/download", nil)
		req.Header.Set("Range", "bytes=-20")
		response, err := app.Test(req, -1)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusPartialContent, response.StatusCode)
		assert.Equal(t, "bytes 0-9/10", response.Header.Get("Content-Range"))
		assert.Equal(t, "0123456789", string(body))
	})

	t.Run("rejects a malformed range", func(t *testing.T) {
		app := request(t)
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/download", nil)
		req.Header.Set("Range", "bytes=x-2")
		response, err := app.Test(req, -1)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		assert.Equal(t, http.StatusRequestedRangeNotSatisfiable, response.StatusCode)
	})

	t.Run("returns not modified for a fresh cached copy", func(t *testing.T) {
		app := request(t)
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/download", nil)
		req.Header.Set("If-Modified-Since", "Fri, 17 Jul 2026 08:00:00 GMT")
		response, err := app.Test(req, -1)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotModified, response.StatusCode)
		assert.Empty(t, body)
	})
}
