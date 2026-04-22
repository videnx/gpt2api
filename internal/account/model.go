package account

import (
	"database/sql"
	"strings"
	"time"
)

// 账号状态常量。
const (
	StatusHealthy    = "healthy"
	StatusWarned     = "warned"
	StatusThrottled  = "throttled"
	StatusSuspicious = "suspicious"
	StatusDead       = "dead"
)

const (
	SourceKindManual      = "manual"
	SourceKindGPT2APISync = "gpt2api_sync"
)

// 刷新来源。
const (
	RefreshSourceRT     = "rt"
	RefreshSourceST     = "st"
	RefreshSourceManual = "manual"
)

// Account 对应 oai_accounts 表。
type Account struct {
	ID                  uint64         `db:"id" json:"id"`
	Email               string         `db:"email" json:"email"`
	AuthTokenEnc        string         `db:"auth_token_enc" json:"-"`
	RefreshTokenEnc     sql.NullString `db:"refresh_token_enc" json:"-"`
	SessionTokenEnc     sql.NullString `db:"session_token_enc" json:"-"`
	TokenExpiresAt      sql.NullTime   `db:"token_expires_at" json:"token_expires_at,omitempty"`
	OAISessionID        string         `db:"oai_session_id" json:"oai_session_id"`
	OAIDeviceID         string         `db:"oai_device_id" json:"oai_device_id"`
	ClientID            string         `db:"client_id" json:"client_id"`
	ChatGPTAccountID    string         `db:"chatgpt_account_id" json:"chatgpt_account_id"`
	AccountType         string         `db:"account_type" json:"account_type"`
	PlanType            string         `db:"plan_type" json:"plan_type"`
	DailyImageQuota     int            `db:"daily_image_quota" json:"daily_image_quota"`
	Status              string         `db:"status" json:"status"`
	SourceKind          string         `db:"source_kind" json:"source_kind"`
	SyncSourceID        sql.NullInt64  `db:"sync_source_id" json:"sync_source_id,omitempty"`
	SyncSourceAccountID sql.NullInt64  `db:"sync_source_account_id" json:"sync_source_account_id,omitempty"`
	AutoSyncEnabled     bool           `db:"auto_sync_enabled" json:"auto_sync_enabled"`
	LastSourceSyncAt    sql.NullTime   `db:"last_source_sync_at" json:"last_source_sync_at,omitempty"`
	LastSourceSyncError string         `db:"last_source_sync_error" json:"last_source_sync_error"`
	WarnedAt            sql.NullTime   `db:"warned_at" json:"warned_at,omitempty"`
	CooldownUntil       sql.NullTime   `db:"cooldown_until" json:"cooldown_until,omitempty"`
	LastUsedAt          sql.NullTime   `db:"last_used_at" json:"last_used_at,omitempty"`
	TodayUsedCount      int            `db:"today_used_count" json:"today_used_count"`
	TodayUsedDate       sql.NullTime   `db:"today_used_date" json:"today_used_date,omitempty"`

	LastRefreshAt     sql.NullTime `db:"last_refresh_at" json:"last_refresh_at,omitempty"`
	LastRefreshSource string       `db:"last_refresh_source" json:"last_refresh_source"`
	RefreshError      string       `db:"refresh_error" json:"refresh_error"`

	ImageQuotaRemaining int          `db:"image_quota_remaining" json:"image_quota_remaining"`
	ImageQuotaTotal     int          `db:"image_quota_total"     json:"image_quota_total"`
	ImageQuotaResetAt   sql.NullTime `db:"image_quota_reset_at"   json:"image_quota_reset_at,omitempty"`
	ImageQuotaUpdatedAt sql.NullTime `db:"image_quota_updated_at" json:"image_quota_updated_at,omitempty"`

	Notes      string        `db:"notes" json:"notes"`
	CreatedAt  time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time     `db:"updated_at" json:"updated_at"`
	DeletedAt  sql.NullTime  `db:"deleted_at" json:"-"`
	SourceName string        `db:"source_name" json:"source_name,omitempty"`
	ProxyID    sql.NullInt64 `db:"proxy_id" json:"proxy_id,omitempty"`
	ProxyHost  string        `db:"proxy_host" json:"proxy_host,omitempty"`
	ProxyPort  int           `db:"proxy_port" json:"proxy_port,omitempty"`

	// 辅助字段(非数据库列):前端展示用标志位。
	HasRT bool `db:"-" json:"has_rt"`
	HasST bool `db:"-" json:"has_st"`
}

// Binding 对应 account_proxy_bindings 表。
type Binding struct {
	AccountID uint64    `db:"account_id" json:"account_id"`
	ProxyID   uint64    `db:"proxy_id" json:"proxy_id"`
	BoundAt   time.Time `db:"bound_at" json:"bound_at"`
}

func ShouldAttemptSourceAutoSync(a *Account, err error) bool {
	if a == nil || err == nil {
		return false
	}
	if a.SourceKind != SourceKindGPT2APISync || !a.AutoSyncEnabled {
		return false
	}

	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	if msg == "" {
		return false
	}

	return strings.Contains(msg, "http=401") ||
		strings.Contains(msg, "unauthorized") ||
		strings.Contains(msg, "invalid token") ||
		strings.Contains(msg, "at 已过期") ||
		strings.Contains(msg, "access token") ||
		strings.Contains(msg, "auth token")
}

func CanManualRefresh(a *Account) bool {
	if a == nil {
		return false
	}
	return a.SourceKind != SourceKindGPT2APISync
}
