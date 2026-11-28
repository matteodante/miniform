package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/karloscodes/cartridge"
	cartridgetestsupport "github.com/karloscodes/cartridge/testsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type requestDBManager struct {
	db  *gorm.DB
	err error
}

func (manager requestDBManager) GetConnection() *gorm.DB { return manager.db }
func (manager requestDBManager) Connect() (*gorm.DB, error) {
	return manager.db, manager.err
}

func TestRequestDB(t *testing.T) {
	t.Run("attaches the request context", func(t *testing.T) {
		app := cartridgetestsupport.NewTestServer(t).Server
		app.Get("/", func(ctx *cartridge.Context) error {
			db, err := requestDB(ctx)
			require.NoError(t, err)
			assert.Same(t, t.Context(), db.Statement.Context)
			return ctx.SendStatus(http.StatusNoContent)
		})
		response, err := app.Test(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		assert.Equal(t, http.StatusNoContent, response.StatusCode)
	})

	t.Run("preserves connection errors", func(t *testing.T) {
		connectionErr := errors.New("database offline")
		ctx := &cartridge.Context{DBManager: requestDBManager{err: connectionErr}}

		_, err := requestDB(ctx)
		assert.ErrorIs(t, err, connectionErr)
	})

	t.Run("rejects a missing manager", func(t *testing.T) {
		_, err := requestDB(&cartridge.Context{})
		assert.EqualError(t, err, "request database manager is unavailable")
	})

	t.Run("rejects an unavailable connection", func(t *testing.T) {
		ctx := &cartridge.Context{DBManager: requestDBManager{}}

		_, err := requestDB(ctx)
		assert.EqualError(t, err, "connect request database: connection is unavailable")
	})
}
