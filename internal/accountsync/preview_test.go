package accountsync

import "testing"

func TestResolvePreviewStatus(t *testing.T) {
	tests := []struct {
		name         string
		hasLinked    bool
		hasConflict  bool
		wantStatus   string
	}{
		{
			name:       "linked account keeps linked state",
			hasLinked:  true,
			wantStatus: PreviewStatusLinked,
		},
		{
			name:        "email conflict is surfaced",
			hasConflict: true,
			wantStatus:  PreviewStatusEmailConflict,
		},
		{
			name:       "otherwise treated as new",
			wantStatus: PreviewStatusNew,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolvePreviewStatus(tt.hasLinked, tt.hasConflict); got != tt.wantStatus {
				t.Fatalf("resolvePreviewStatus() = %q, want %q", got, tt.wantStatus)
			}
		})
	}
}
