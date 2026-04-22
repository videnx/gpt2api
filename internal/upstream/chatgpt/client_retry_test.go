package chatgpt

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func textResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"text/html"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestChatRequirementsRetriesEOF(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	c := &Client{
		opts: Options{
			BaseURL:   BaseURL,
			AuthToken: "token",
			DeviceID:  "device",
			UserAgent: DefaultUserAgent,
			Language:  DefaultLanguage,
		},
		hc: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.Method == http.MethodGet && req.URL.Path == "/":
					return textResponse(http.StatusOK, "<html></html>"), nil
				case req.Method == http.MethodPost && req.URL.Path == "/backend-api/sentinel/chat-requirements":
					if attempts.Add(1) == 1 {
						return nil, io.EOF
					}
					return jsonResponse(http.StatusOK, `{"token":"chat-token","persona":"chatgpt-paid","proofofwork":{"required":false},"turnstile":{"required":false}}`), nil
				default:
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
					return nil, nil
				}
			}),
		},
	}

	got, err := c.ChatRequirements(context.Background())
	if err != nil {
		t.Fatalf("ChatRequirements() error = %v", err)
	}
	if got.Token != "chat-token" {
		t.Fatalf("token = %q, want %q", got.Token, "chat-token")
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d, want 2", attempts.Load())
	}
}

func TestChatRequirementsDoesNotRetryHTTPError(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	c := &Client{
		opts: Options{
			BaseURL:   BaseURL,
			AuthToken: "token",
			DeviceID:  "device",
			UserAgent: DefaultUserAgent,
			Language:  DefaultLanguage,
		},
		hc: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.Method == http.MethodGet && req.URL.Path == "/":
					return textResponse(http.StatusOK, "<html></html>"), nil
				case req.Method == http.MethodPost && req.URL.Path == "/backend-api/sentinel/chat-requirements":
					attempts.Add(1)
					return jsonResponse(http.StatusUnauthorized, `{"detail":"expired"}`), nil
				default:
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL.Path)
					return nil, nil
				}
			}),
		},
	}

	_, err := c.ChatRequirements(context.Background())
	if err == nil {
		t.Fatal("ChatRequirements() error = nil, want error")
	}
	if attempts.Load() != 1 {
		t.Fatalf("attempts = %d, want 1", attempts.Load())
	}
}
