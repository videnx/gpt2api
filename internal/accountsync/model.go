package accountsync

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

const (
	PreviewStatusNew           = "new"
	PreviewStatusLinked        = "linked"
	PreviewStatusEmailConflict = "email_conflict"
	PreviewStatusMissingToken  = "missing_access_token"
	PreviewStatusMissingEmail  = "missing_email"
	SourceProtocolSub2APIAdmin = "sub2api_admin"
)

func resolvePreviewStatus(hasLinked bool, hasConflict bool, hasAccessToken bool, hasEmail bool) string {
	if !hasAccessToken {
		return PreviewStatusMissingToken
	}
	if !hasEmail {
		return PreviewStatusMissingEmail
	}
	if hasLinked {
		return PreviewStatusLinked
	}
	if hasConflict {
		return PreviewStatusEmailConflict
	}
	return PreviewStatusNew
}

type SyncSource struct {
	ID          uint64       `db:"id" json:"id"`
	Name        string       `db:"name" json:"name"`
	Protocol    string       `db:"protocol" json:"protocol"`
	BaseURL     string       `db:"base_url" json:"base_url"`
	BasePath    string       `db:"base_path" json:"base_path"`
	AdminKeyEnc string       `db:"admin_key_enc" json:"-"`
	SyncKeyEnc  string       `db:"sync_key_enc" json:"-"`
	Enabled     bool         `db:"enabled" json:"enabled"`
	Notes       string       `db:"notes" json:"notes"`
	CreatedAt   time.Time    `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time    `db:"updated_at" json:"updated_at"`
	DeletedAt   sql.NullTime `db:"deleted_at" json:"-"`
	HasAdminKey bool         `db:"-" json:"has_admin_key"`
}

type SourceUpsertInput struct {
	Name     string `json:"name"`
	BaseURL  string `json:"base_url"`
	AdminKey string `json:"admin_key"`
	Enabled  *bool  `json:"enabled"`
	Notes    string `json:"notes"`
}

type PreviewInput struct {
	SyncSourceID uint64 `json:"sync_source_id"`
	Page         int    `json:"page"`
	PageSize     int    `json:"page_size"`
	Keyword      string `json:"keyword"`
}

type ApplyInput struct {
	SyncSourceID uint64   `json:"sync_source_id"`
	AccountIDs   []uint64 `json:"account_ids"`
}

type UpstreamAccountCredentials struct {
	AccessToken  string         `json:"access_token"`
	RefreshToken string         `json:"refresh_token"`
	Email        string         `json:"email"`
	ClientID     string         `json:"client_id"`
	PlanType     string         `json:"plan_type"`
	ExpiresAt    FlexibleString `json:"expires_at"`
}

type UpstreamAccountProxy struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Status   string `json:"status"`
}

type UpstreamAccountGroup struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type UpstreamAccountItem struct {
	ID                 uint64                     `json:"id"`
	Name               string                     `json:"name"`
	Notes              string                     `json:"notes"`
	Platform           string                     `json:"platform"`
	Type               string                     `json:"type"`
	Status             string                     `json:"status"`
	CreatedAt          string                     `json:"created_at,omitempty"`
	UpdatedAt          string                     `json:"updated_at,omitempty"`
	Schedulable        bool                       `json:"schedulable"`
	GroupIDs           []uint64                   `json:"group_ids,omitempty"`
	Groups             []UpstreamAccountGroup     `json:"groups,omitempty"`
	Proxy              *UpstreamAccountProxy      `json:"proxy,omitempty"`
	CurrentConcurrency int                        `json:"current_concurrency,omitempty"`
	ErrorMessage       string                     `json:"error_message,omitempty"`
	Credentials        UpstreamAccountCredentials `json:"credentials"`
}

func (item UpstreamAccountItem) Email() string {
	return item.Credentials.Email
}

func (item UpstreamAccountItem) HasAccessToken() bool {
	return item.Credentials.AccessToken != ""
}

func (item UpstreamAccountItem) HasRefreshToken() bool {
	return item.Credentials.RefreshToken != ""
}

type FlexibleString string

func (s *FlexibleString) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*s = ""
		return nil
	}

	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*s = FlexibleString(text)
		return nil
	}

	var number json.Number
	if err := json.Unmarshal(data, &number); err == nil {
		*s = FlexibleString(number.String())
		return nil
	}

	return fmt.Errorf("unsupported flexible string value: %s", string(data))
}

type PreviewItem struct {
	Remote         UpstreamAccountItem `json:"remote"`
	Status         string              `json:"status"`
	LocalAccountID uint64              `json:"local_account_id,omitempty"`
	LocalEmail     string              `json:"local_email,omitempty"`
	SourceName     string              `json:"source_name,omitempty"`
}

type PreviewPayload struct {
	Source   *SyncSource   `json:"source"`
	List     []PreviewItem `json:"list"`
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

type ApplyResultItem struct {
	RemoteAccountID uint64 `json:"remote_account_id"`
	Email           string `json:"email"`
	Status          string `json:"status"`
	LocalAccountID  uint64 `json:"local_account_id,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

type ApplyResult struct {
	Created int               `json:"created"`
	Updated int               `json:"updated"`
	Skipped int               `json:"skipped"`
	Items   []ApplyResultItem `json:"items"`
}
