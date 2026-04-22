package account

import "testing"

func TestShouldRetryProbeDirect(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "unexpected eof retries direct", err: errString("Post \"https://chatgpt.com/backend-api/conversation/init\": unexpected EOF"), want: true},
		{name: "connection reset retries direct", err: errString("read tcp 1.1.1.1:1234->2.2.2.2:5678: read: connection reset by peer"), want: true},
		{name: "proxy connect eof retries direct", err: errString("bootstrap GET /: read CONNECT response: unexpected EOF"), want: true},
		{name: "401 does not retry direct", err: errString("conversation/init http=401 body=expired"), want: false},
		{name: "429 does not retry direct", err: errString("conversation/init http=429 body=rate limited"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldRetryProbeDirect(tt.err); got != tt.want {
				t.Fatalf("shouldRetryProbeDirect() = %v, want %v", got, tt.want)
			}
		})
	}
}
