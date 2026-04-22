package accountsync

import "testing"

func TestResolvePreviewStatus(t *testing.T) {
	tests := []struct {
		name           string
		hasLinked      bool
		hasConflict    bool
		hasAccessToken bool
		hasEmail       bool
		wantStatus     string
	}{
		{
			name:           "missing access token is blocked before any matching logic",
			hasAccessToken: false,
			hasEmail:       true,
			wantStatus:     PreviewStatusMissingToken,
		},
		{
			name:           "missing email is blocked before conflict logic",
			hasAccessToken: true,
			hasEmail:       false,
			wantStatus:     PreviewStatusMissingEmail,
		},
		{
			name:           "linked account keeps linked state",
			hasLinked:      true,
			hasAccessToken: true,
			hasEmail:       true,
			wantStatus:     PreviewStatusLinked,
		},
		{
			name:           "email conflict is surfaced",
			hasConflict:    true,
			hasAccessToken: true,
			hasEmail:       true,
			wantStatus:     PreviewStatusEmailConflict,
		},
		{
			name:           "otherwise treated as new",
			hasAccessToken: true,
			hasEmail:       true,
			wantStatus:     PreviewStatusNew,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolvePreviewStatus(tt.hasLinked, tt.hasConflict, tt.hasAccessToken, tt.hasEmail); got != tt.wantStatus {
				t.Fatalf("resolvePreviewStatus() = %q, want %q", got, tt.wantStatus)
			}
		})
	}
}

func TestMatchesPreviewKeyword(t *testing.T) {
	row := UpstreamAccountItem{
		Name:  "260420#Summer#alpha@example.com#Plus",
		Notes: "import-note",
		Credentials: UpstreamAccountCredentials{
			Email: "alpha@example.com",
		},
	}

	tests := []struct {
		keyword string
		want    bool
	}{
		{keyword: "plus", want: true},
		{keyword: "ALPHA@", want: true},
		{keyword: "import-note", want: true},
		{keyword: "team", want: false},
		{keyword: "", want: true},
	}

	for _, tt := range tests {
		if got := matchesPreviewKeyword(row, tt.keyword); got != tt.want {
			t.Fatalf("matchesPreviewKeyword(%q) = %v, want %v", tt.keyword, got, tt.want)
		}
	}
}

func TestPaginatePreviewItems(t *testing.T) {
	rows := []UpstreamAccountItem{
		{ID: 1, Name: "first"},
		{ID: 2, Name: "second"},
		{ID: 3, Name: "third"},
		{ID: 4, Name: "fourth"},
		{ID: 5, Name: "fifth"},
	}

	pageRows, total, page, pageSize := paginatePreviewItems(rows, 2, 2)
	if total != 5 || page != 2 || pageSize != 2 {
		t.Fatalf("unexpected pagination meta: total=%d page=%d pageSize=%d", total, page, pageSize)
	}
	if len(pageRows) != 2 || pageRows[0].ID != 3 || pageRows[1].ID != 4 {
		t.Fatalf("unexpected page rows: %+v", pageRows)
	}

	lastRows, total, page, pageSize := paginatePreviewItems(rows, 3, 2)
	if total != 5 || page != 3 || pageSize != 2 {
		t.Fatalf("unexpected last-page meta: total=%d page=%d pageSize=%d", total, page, pageSize)
	}
	if len(lastRows) != 1 || lastRows[0].ID != 5 {
		t.Fatalf("unexpected last page rows: %+v", lastRows)
	}
}

func TestNormalizeSyncedAccountStatus(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "", want: "healthy"},
		{input: "healthy", want: "healthy"},
		{input: "active", want: "healthy"},
		{input: "warned", want: "warned"},
		{input: "throttled", want: "throttled"},
		{input: "suspicious", want: "suspicious"},
		{input: "dead", want: "dead"},
		{input: "disabled", want: "dead"},
		{input: "unknown", want: "healthy"},
	}

	for _, tt := range tests {
		if got := normalizeSyncedAccountStatus(tt.input); got != tt.want {
			t.Fatalf("normalizeSyncedAccountStatus(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
