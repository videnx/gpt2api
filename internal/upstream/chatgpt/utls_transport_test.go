package chatgpt

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestShouldRetryDirect(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "connect eof", err: errors.New("read CONNECT response: unexpected EOF"), want: true},
		{name: "connection reset", err: errors.New("Post \"https://chatgpt.com\": connection reset by peer"), want: true},
		{name: "proxyconnect", err: errors.New("proxyconnect tcp: unexpected EOF"), want: true},
		{name: "http 401", err: errors.New("chatgpt upstream 401: expired"), want: false},
		{name: "timeout", err: errors.New("context deadline exceeded"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldRetryDirect(tt.err); got != tt.want {
				t.Fatalf("shouldRetryDirect() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCloneRequestForRetry(t *testing.T) {
	req, err := http.NewRequest(http.MethodPost, "https://example.com", strings.NewReader(`{"ok":true}`))
	if err != nil {
		t.Fatal(err)
	}
	cloned, err := cloneRequestForRetry(req)
	if err != nil {
		t.Fatalf("cloneRequestForRetry() error = %v", err)
	}
	buf := make([]byte, 11)
	n, err := cloned.Body.Read(buf)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("read cloned body error = %v", err)
	}
	if got := string(buf[:n]); got != `{"ok":true}` {
		t.Fatalf("cloned body = %q", got)
	}
}
