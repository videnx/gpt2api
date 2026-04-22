package proxy

import "testing"

func TestProbeStatusForChatGPTConversationInit(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{status: 200, want: true},
		{status: 401, want: true},
		{status: 403, want: true},
		{status: 429, want: true},
		{status: 500, want: false},
		{status: 407, want: false},
	}

	for _, tt := range tests {
		if got := isProbeSuccessStatus("https://chatgpt.com/backend-api/conversation/init", tt.status); got != tt.want {
			t.Fatalf("isProbeSuccessStatus(conversation_init, %d) = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestProbeStatusForGenericTarget(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{status: 204, want: true},
		{status: 302, want: true},
		{status: 401, want: false},
		{status: 500, want: false},
	}

	for _, tt := range tests {
		if got := isProbeSuccessStatus("https://www.gstatic.com/generate_204", tt.status); got != tt.want {
			t.Fatalf("isProbeSuccessStatus(generic, %d) = %v, want %v", tt.status, got, tt.want)
		}
	}
}
