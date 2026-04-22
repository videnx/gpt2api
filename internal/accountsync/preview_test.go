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
