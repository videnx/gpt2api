package account

import "testing"

func TestCanManualRefresh(t *testing.T) {
	tests := []struct {
		name    string
		account *Account
		want    bool
	}{
		{
			name: "manual account can refresh",
			account: &Account{
				SourceKind: SourceKindManual,
			},
			want: true,
		},
		{
			name:    "empty source kind defaults to refreshable",
			account: &Account{},
			want:    true,
		},
		{
			name: "synced account cannot refresh manually",
			account: &Account{
				SourceKind: SourceKindGPT2APISync,
			},
			want: false,
		},
		{
			name:    "nil account cannot refresh manually",
			account: nil,
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanManualRefresh(tt.account); got != tt.want {
				t.Fatalf("CanManualRefresh() = %v, want %v", got, tt.want)
			}
		})
	}
}
