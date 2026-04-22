package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/432539/gpt2api/internal/apikey"
	"github.com/432539/gpt2api/internal/image"
	modelpkg "github.com/432539/gpt2api/internal/model"
)

type fakeModelCatalog struct {
	model *modelpkg.Model
}

func (f *fakeModelCatalog) BySlug(_ context.Context, slug string) (*modelpkg.Model, error) {
	if f.model != nil && f.model.Slug == slug {
		return f.model, nil
	}
	return nil, nil
}

func (f *fakeModelCatalog) ListEnabled(_ context.Context) ([]*modelpkg.Model, error) {
	if f.model == nil {
		return nil, nil
	}
	return []*modelpkg.Model{f.model}, nil
}

type fakeImageTaskStore struct {
	mu            sync.Mutex
	created       []*image.Task
	updatedTaskID string
	updatedCost   int64
}

func (f *fakeImageTaskStore) Create(_ context.Context, t *image.Task) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *t
	f.created = append(f.created, &cp)
	return nil
}

func (f *fakeImageTaskStore) Get(_ context.Context, taskID string) (*image.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.created {
		if t.TaskID == taskID {
			cp := *t
			return &cp, nil
		}
	}
	return nil, image.ErrNotFound
}

func (f *fakeImageTaskStore) UpdateCost(_ context.Context, taskID string, cost int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updatedTaskID = taskID
	f.updatedCost = cost
	return nil
}

type fakeImageRunner struct {
	started chan image.RunOptions
	done    chan struct{}
	result  *image.RunResult
}

func (f *fakeImageRunner) Run(_ context.Context, opt image.RunOptions) *image.RunResult {
	f.started <- opt
	if f.done != nil {
		<-f.done
	}
	if f.result != nil {
		return f.result
	}
	return &image.RunResult{Status: image.StatusSuccess}
}

type fakeBillingService struct {
	mu          sync.Mutex
	settleCalls int
	refundCalls int
	lastSettle  int64
	lastRefund  int64
}

func (f *fakeBillingService) PreDeduct(context.Context, uint64, uint64, int64, string, string) error {
	return nil
}

func (f *fakeBillingService) Refund(_ context.Context, _ uint64, _ uint64, amount int64, _ string, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refundCalls++
	f.lastRefund = amount
	return nil
}

func (f *fakeBillingService) Settle(_ context.Context, _ uint64, _ uint64, _ int64, actualAmount int64, _ string, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settleCalls++
	f.lastSettle = actualAmount
	return nil
}

func TestImageGenerationsAsyncReturnsAcceptedImmediately(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	store := &fakeImageTaskStore{}
	runner := &fakeImageRunner{
		started: make(chan image.RunOptions, 1),
		done:    make(chan struct{}),
	}
	h := &ImagesHandler{
		Handler: &Handler{
			Models: &fakeModelCatalog{
				model: &modelpkg.Model{
					ID:                1,
					Slug:              "gpt-image-2",
					Type:              modelpkg.TypeImage,
					ImagePricePerCall: 0,
					Enabled:           true,
				},
			},
		},
		Runner: runner,
		DAO:    store,
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/v1/images/generations",
		strings.NewReader(`{"model":"gpt-image-2","prompt":"cat portrait","async":true}`))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Set(apikey.CtxKey, &apikey.APIKey{ID: 11, UserID: 22, Enabled: true})

	h.ImageGenerations(c)

	var out ImageGenResponse
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if w.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusAccepted, w.Body.String())
	}
	if out.TaskID == "" {
		t.Fatalf("task_id is empty")
	}
	if out.Status != image.StatusQueued {
		t.Fatalf("status = %q, want %q", out.Status, image.StatusQueued)
	}

	select {
	case got := <-runner.started:
		if got.TaskID != out.TaskID {
			t.Fatalf("runner task_id = %q, want %q", got.TaskID, out.TaskID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("async runner was not started")
	}

	close(runner.done)
}

func TestRunImageGenerationAsyncSettlesSuccessfulTask(t *testing.T) {
	t.Parallel()

	store := &fakeImageTaskStore{}
	billing := &fakeBillingService{}
	runner := &fakeImageRunner{
		started: make(chan image.RunOptions, 1),
		result: &image.RunResult{
			Status:     image.StatusSuccess,
			AccountID:  7,
			DurationMs: 12,
		},
	}
	h := &ImagesHandler{
		Handler: &Handler{Billing: billing},
		Runner:  runner,
		DAO:     store,
	}

	h.runImageGenerationAsync(asyncImageJob{
		APIKey:       &apikey.APIKey{ID: 11, UserID: 22},
		TaskID:       "img_async_ok",
		RefID:        "ref_ok",
		Cost:         33,
		ClientIP:     "127.0.0.1",
		UserAgent:    "test",
		UsageModelID: 1,
		RunOptions:   image.RunOptions{TaskID: "img_async_ok"},
	})

	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		store.mu.Lock()
		updatedTaskID, updatedCost := store.updatedTaskID, store.updatedCost
		store.mu.Unlock()
		billing.mu.Lock()
		settleCalls, refundCalls := billing.settleCalls, billing.refundCalls
		billing.mu.Unlock()
		if updatedTaskID == "img_async_ok" && updatedCost == 33 && settleCalls == 1 && refundCalls == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("async success path did not settle and update cost")
}

func TestRunImageGenerationAsyncRefundsFailedTask(t *testing.T) {
	t.Parallel()

	billing := &fakeBillingService{}
	runner := &fakeImageRunner{
		started: make(chan image.RunOptions, 1),
		result: &image.RunResult{
			Status:       image.StatusFailed,
			AccountID:    7,
			ErrorCode:    image.ErrUpstream,
			ErrorMessage: "boom",
			DurationMs:   9,
		},
	}
	h := &ImagesHandler{
		Handler: &Handler{Billing: billing},
		Runner:  runner,
		DAO:     &fakeImageTaskStore{},
	}

	h.runImageGenerationAsync(asyncImageJob{
		APIKey:       &apikey.APIKey{ID: 11, UserID: 22},
		TaskID:       "img_async_fail",
		RefID:        "ref_fail",
		Cost:         44,
		ClientIP:     "127.0.0.1",
		UserAgent:    "test",
		UsageModelID: 1,
		RunOptions:   image.RunOptions{TaskID: "img_async_fail"},
	})

	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		billing.mu.Lock()
		settleCalls, refundCalls, lastRefund := billing.settleCalls, billing.refundCalls, billing.lastRefund
		billing.mu.Unlock()
		if settleCalls == 0 && refundCalls == 1 && lastRefund == 44 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("async failure path did not refund cost")
}
