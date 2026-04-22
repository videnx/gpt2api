package accountsync

import (
	"database/sql"
	"time"
)

const (
	PreviewStatusNew           = "new"
	PreviewStatusLinked        = "linked"
	PreviewStatusEmailConflict = "email_conflict"
)

func resolvePreviewStatus(hasLinked bool, hasConflict bool) string {
	if hasLinked {
		return PreviewStatusLinked
	}
	if hasConflict {
		return PreviewStatusEmailConflict
	}
	return PreviewStatusNew
}

type SyncSource struct {
	ID         uint64       `db:"id" json:"id"`
	Name       string       `db:"name" json:"name"`
	BaseURL    string       `db:"base_url" json:"base_url"`
	SyncKeyEnc string       `db:"sync_key_enc" json:"-"`
	Enabled    bool         `db:"enabled" json:"enabled"`
	Notes      string       `db:"notes" json:"notes"`
	CreatedAt  time.Time    `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time    `db:"updated_at" json:"updated_at"`
	DeletedAt  sql.NullTime `db:"deleted_at" json:"-"`
	HasSyncKey bool         `db:"-" json:"has_sync_key"`
}

type SourceUpsertInput struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	SyncKey string `json:"sync_key"`
	Enabled *bool  `json:"enabled"`
	Notes   string `json:"notes"`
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

type UpstreamAccountItem struct {
	ID               uint64 `json:"id"`
	Email            string `json:"email"`
	ClientID         string `json:"client_id"`
	ChatGPTAccountID string `json:"chatgpt_account_id"`
	AccountType      string `json:"account_type"`
	PlanType         string `json:"plan_type"`
	Status           string `json:"status"`
	Notes            string `json:"notes"`
	HasRT            bool   `json:"has_rt"`
	HasST            bool   `json:"has_st"`
	TokenExpiresAt   string `json:"token_expires_at,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
}

type UpstreamPulledAccount struct {
	ID               uint64 `json:"id"`
	Email            string `json:"email"`
	ClientID         string `json:"client_id"`
	ChatGPTAccountID string `json:"chatgpt_account_id"`
	AccountType      string `json:"account_type"`
	PlanType         string `json:"plan_type"`
	Status           string `json:"status"`
	Notes            string `json:"notes"`
	TokenExpiresAt   string `json:"token_expires_at,omitempty"`
	AuthToken        string `json:"auth_token"`
	RefreshToken     string `json:"refresh_token"`
	SessionToken     string `json:"session_token"`
}

type PreviewItem struct {
	Remote         UpstreamAccountItem `json:"remote"`
	Status         string              `json:"status"`
	LocalAccountID uint64              `json:"local_account_id,omitempty"`
	LocalEmail     string              `json:"local_email,omitempty"`
	SourceName     string              `json:"source_name,omitempty"`
}

type PreviewPayload struct {
	Source   *SyncSource     `json:"source"`
	List     []PreviewItem   `json:"list"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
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
