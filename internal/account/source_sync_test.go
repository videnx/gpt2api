package account

import "testing"

func TestShouldAttemptSourceAutoSync(t *testing.T) {
	tests := []struct {
		name    string
		account *Account
		err     error
		want    bool
	}{
		{
			name: "sync account with auto sync enabled retries on 401-style error",
			account: &Account{
				SourceKind:      SourceKindGPT2APISync,
				AutoSyncEnabled: true,
			},
			err:  errString("conversation/init http=401 body=expired"),
			want: true,
		},
		{
			name: "sync account with auto sync enabled retries on AT expired error",
			account: &Account{
				SourceKind:      SourceKindGPT2APISync,
				AutoSyncEnabled: true,
			},
			err:  errString("AT 已过期,无法探测额度"),
			want: true,
		},
		{
			name: "sync account without auto sync does not retry",
			account: &Account{
				SourceKind:      SourceKindGPT2APISync,
				AutoSyncEnabled: false,
			},
			err:  errString("conversation/init http=401 body=expired"),
			want: false,
		},
		{
			name: "manual account does not retry",
			account: &Account{
				SourceKind:      SourceKindManual,
				AutoSyncEnabled: true,
			},
			err:  errString("conversation/init http=401 body=expired"),
			want: false,
		},
		{
			name: "sync account does not retry on non-auth error",
			account: &Account{
				SourceKind:      SourceKindGPT2APISync,
				AutoSyncEnabled: true,
			},
			err:  errString("conversation/init http=429 body=rate limited"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShouldAttemptSourceAutoSync(tt.account, tt.err); got != tt.want {
				t.Fatalf("ShouldAttemptSourceAutoSync() = %v, want %v", got, tt.want)
			}
		})
	}
}

type errString string

func (e errString) Error() string { return string(e) }
