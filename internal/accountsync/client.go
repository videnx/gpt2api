package accountsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) ListAccounts(ctx context.Context, baseURL, syncKey string, page, pageSize int, keyword string) ([]UpstreamAccountItem, int64, int, int, error) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil {
		return nil, 0, 0, 0, err
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/api/sync/accounts"
	query := base.Query()
	if page > 0 {
		query.Set("page", fmt.Sprintf("%d", page))
	}
	if pageSize > 0 {
		query.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if trimmed := strings.TrimSpace(keyword); trimmed != "" {
		query.Set("keyword", trimmed)
	}
	base.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	req.Header.Set("X-Account-Sync-Key", syncKey)

	var envelope struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			List     []UpstreamAccountItem `json:"list"`
			Total    int64                 `json:"total"`
			Page     int                   `json:"page"`
			PageSize int                   `json:"page_size"`
		} `json:"data"`
	}
	if err := c.doJSON(req, &envelope); err != nil {
		return nil, 0, 0, 0, err
	}
	if envelope.Code != 0 {
		return nil, 0, 0, 0, errors.New(envelope.Message)
	}
	return envelope.Data.List, envelope.Data.Total, envelope.Data.Page, envelope.Data.PageSize, nil
}

func (c *Client) PullAccounts(ctx context.Context, baseURL, syncKey string, accountIDs []uint64) ([]UpstreamPulledAccount, error) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil {
		return nil, err
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/api/sync/accounts/pull"
	body, _ := json.Marshal(map[string]any{
		"account_ids": accountIDs,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Account-Sync-Key", syncKey)

	var envelope struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items []UpstreamPulledAccount `json:"items"`
		} `json:"data"`
	}
	if err := c.doJSON(req, &envelope); err != nil {
		return nil, err
	}
	if envelope.Code != 0 {
		return nil, errors.New(envelope.Message)
	}
	return envelope.Data.Items, nil
}

func (c *Client) doJSON(req *http.Request, target any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var payload struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&payload)
		if strings.TrimSpace(payload.Message) != "" {
			return errors.New(payload.Message)
		}
		return fmt.Errorf("sync request failed: http %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}
