package image

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToViewUsesProxyURLsInsteadOfStoredResultURLs(t *testing.T) {
	t.Parallel()

	fileIDs, _ := json.Marshal([]string{"file_alpha", "sed:file_beta"})
	resultURLs, _ := json.Marshal([]string{
		"https://chatgpt.com/backend-api/estuary/content?id=file_alpha",
		"https://files.oaiusercontent.com/file_beta",
	})

	got := toView(&Task{
		TaskID:     "img_test_123",
		FileIDs:    fileIDs,
		ResultURLs: resultURLs,
	})

	if len(got.ImageURLs) != 2 {
		t.Fatalf("len(image_urls) = %d, want 2", len(got.ImageURLs))
	}
	for i, url := range got.ImageURLs {
		if !strings.HasPrefix(url, "/p/img/img_test_123/") {
			t.Fatalf("image_urls[%d] = %q, want proxy path", i, url)
		}
		if strings.Contains(url, "chatgpt.com") || strings.Contains(url, "oaiusercontent.com") {
			t.Fatalf("image_urls[%d] leaked upstream url: %q", i, url)
		}
	}
	if got.FileIDs[1] != "file_beta" {
		t.Fatalf("file_ids[1] = %q, want %q", got.FileIDs[1], "file_beta")
	}
}

func TestToViewReturnsEmptyImageURLsWithoutFileIDs(t *testing.T) {
	t.Parallel()

	resultURLs, _ := json.Marshal([]string{
		"https://chatgpt.com/backend-api/estuary/content?id=file_alpha",
	})

	got := toView(&Task{
		TaskID:     "img_empty",
		ResultURLs: resultURLs,
	})

	if len(got.ImageURLs) != 0 {
		t.Fatalf("len(image_urls) = %d, want 0", len(got.ImageURLs))
	}
}
