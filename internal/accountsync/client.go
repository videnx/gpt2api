package accountsync

import (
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

func (c *Client) ListAccounts(
	ctx context.Context,
	baseURL string,
	basePath string,
	adminKey string,
	page int,
	pageSize int,
	keyword string,
) ([]UpstreamAccountItem, int64, int, int, error) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil {
		return nil, 0, 0, 0, err
	}
	normalizedBasePath := strings.Trim(strings.TrimSpace(basePath), "/")
	base.Path = strings.TrimRight(base.Path, "/") + "/" + normalizedBasePath + "/admin/accounts"
	query := base.Query()
	if page > 0 {
		query.Set("page", fmt.Sprintf("%d", page))
	}
	if pageSize > 0 {
		query.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	query.Set("platform", "")
	query.Set("type", "")
	query.Set("status", "")
	query.Set("privacy_mode", "")
	query.Set("group", "")
	query.Set("search", strings.TrimSpace(keyword))
	query.Set("sort_by", "status")
	query.Set("sort_order", "desc")
	query.Set("timezone", "Asia/Shanghai")
	base.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("accept-language", "zh")
	req.Header.Set("referer", strings.TrimRight(strings.TrimSpace(baseURL), "/")+"/admin/accounts")
	req.Header.Set("user-agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36")
	req.Header.Set("x-api-key", adminKey)

	var envelope struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items    []UpstreamAccountItem `json:"items"`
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
	return envelope.Data.Items, envelope.Data.Total, envelope.Data.Page, envelope.Data.PageSize, nil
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
