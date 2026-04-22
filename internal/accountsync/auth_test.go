package accountsync

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSyncAPIAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	run := func(settings SyncAPISettings, provided string) int {
		router := gin.New()
		router.GET("/api/sync/accounts", SyncAPIAuth(settings), func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})
		req := httptest.NewRequest(http.MethodGet, "/api/sync/accounts", nil)
		if provided != "" {
			req.Header.Set("X-Account-Sync-Key", provided)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder.Code
	}

	t.Run("disabled settings returns forbidden", func(t *testing.T) {
		status := run(fakeSyncAPISettings{enabled: false, key: "demo-key"}, "demo-key")
		if status != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", status, http.StatusForbidden)
		}
	})

	t.Run("wrong key returns unauthorized", func(t *testing.T) {
		status := run(fakeSyncAPISettings{enabled: true, key: "demo-key"}, "wrong-key")
		if status != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", status, http.StatusUnauthorized)
		}
	})

	t.Run("matching key passes through", func(t *testing.T) {
		status := run(fakeSyncAPISettings{enabled: true, key: "demo-key"}, "demo-key")
		if status != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", status, http.StatusNoContent)
		}
	})
}

type fakeSyncAPISettings struct {
	enabled bool
	key     string
}

func (f fakeSyncAPISettings) AccountSyncAPIEnabled() bool { return f.enabled }
func (f fakeSyncAPISettings) AccountSyncAPIKey() string   { return f.key }
