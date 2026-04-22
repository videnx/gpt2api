package accountsync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientListAccountsUsesSub2APIAdminProtocol(t *testing.T) {
	t.Parallel()

	var capturedPath string
	var capturedAPIKey string
	var capturedQuery map[string]string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedAPIKey = r.Header.Get("x-api-key")
		capturedQuery = map[string]string{}
		for key := range r.URL.Query() {
			capturedQuery[key] = r.URL.Query().Get(key)
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":    0,
			"message": "success",
			"data": map[string]any{
				"items": []map[string]any{
					{
						"id":          1,
						"name":        "alpha",
						"notes":       "note",
						"platform":    "openai",
						"type":        "oauth",
						"status":      "active",
						"schedulable": true,
						"created_at":  "2026-04-22T00:00:00Z",
						"updated_at":  "2026-04-22T00:00:00Z",
						"credentials": map[string]any{
							"access_token":  "at-1",
							"refresh_token": "rt-1",
							"email":         "alpha@example.com",
							"client_id":     "app-1",
							"plan_type":     "plus",
							"expires_at":    1777334400,
						},
					},
				},
				"total":     1,
				"page":      1,
				"page_size": 20,
				"pages":     1,
			},
		})
	}))
	defer server.Close()

	client := NewClient()
	items, total, page, pageSize, err := client.ListAccounts(
		context.Background(),
		server.URL,
		"/api/v1",
		"admin-key-1",
		1,
		20,
		"alpha@example.com",
	)
	if err != nil {
		t.Fatalf("ListAccounts() error = %v", err)
	}

	if capturedPath != "/api/v1/admin/accounts" {
		t.Fatalf("capturedPath = %q, want %q", capturedPath, "/api/v1/admin/accounts")
	}
	if capturedAPIKey != "admin-key-1" {
		t.Fatalf("capturedAPIKey = %q, want %q", capturedAPIKey, "admin-key-1")
	}
	expectedQuery := map[string]string{
		"page":         "1",
		"page_size":    "20",
		"search":       "alpha@example.com",
		"sort_by":      "status",
		"sort_order":   "desc",
		"timezone":     "Asia/Shanghai",
		"platform":     "",
		"type":         "",
		"status":       "",
		"privacy_mode": "",
		"group":        "",
	}
	for key, want := range expectedQuery {
		got, ok := capturedQuery[key]
		if !ok {
			t.Fatalf("missing query key %q", key)
		}
		if got != want {
			t.Fatalf("query %q = %q, want %q", key, got, want)
		}
	}

	if total != 1 || page != 1 || pageSize != 20 {
		t.Fatalf("unexpected pagination: total=%d page=%d pageSize=%d", total, page, pageSize)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0].Email() != "alpha@example.com" {
		t.Fatalf("items[0].Email() = %q, want %q", items[0].Email(), "alpha@example.com")
	}
	if items[0].Credentials.ExpiresAt != "1777334400" {
		t.Fatalf("items[0].Credentials.ExpiresAt = %q, want %q", items[0].Credentials.ExpiresAt, "1777334400")
	}
	if !items[0].HasAccessToken() || !items[0].HasRefreshToken() {
		t.Fatalf("expected credentials to be present in parsed item")
	}
}
