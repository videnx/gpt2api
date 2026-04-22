package accountsync

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/432539/gpt2api/internal/account"
)

var ErrSourceNotFound = errors.New("同步来源不存在")

const accountWithSourceSelect = `
SELECT
  a.*,
  COALESCE(s.name, '') AS source_name
FROM oai_accounts a
LEFT JOIN account_sync_sources s
  ON s.id = a.sync_source_id
 AND s.deleted_at IS NULL
`

type DAO struct{ db *sqlx.DB }

func NewDAO(db *sqlx.DB) *DAO { return &DAO{db: db} }

func (d *DAO) ListSources(ctx context.Context) ([]*SyncSource, error) {
	rows := make([]*SyncSource, 0, 16)
	if err := d.db.SelectContext(ctx, &rows, `
SELECT * FROM account_sync_sources
WHERE deleted_at IS NULL
ORDER BY id DESC`); err != nil {
		return nil, err
	}
	for _, row := range rows {
		row.HasAdminKey = strings.TrimSpace(row.AdminKeyEnc) != "" || strings.TrimSpace(row.SyncKeyEnc) != ""
		if strings.TrimSpace(row.Protocol) == "" {
			row.Protocol = SourceProtocolSub2APIAdmin
		}
		if strings.TrimSpace(row.BasePath) == "" {
			row.BasePath = "/api/v1"
		}
	}
	return rows, nil
}

func (d *DAO) GetSourceByID(ctx context.Context, id uint64) (*SyncSource, error) {
	var row SyncSource
	err := d.db.GetContext(ctx, &row, `
SELECT * FROM account_sync_sources
WHERE id = ? AND deleted_at IS NULL
LIMIT 1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSourceNotFound
	}
	if err != nil {
		return nil, err
	}
	row.HasAdminKey = strings.TrimSpace(row.AdminKeyEnc) != "" || strings.TrimSpace(row.SyncKeyEnc) != ""
	if strings.TrimSpace(row.Protocol) == "" {
		row.Protocol = SourceProtocolSub2APIAdmin
	}
	if strings.TrimSpace(row.BasePath) == "" {
		row.BasePath = "/api/v1"
	}
	return &row, nil
}

func (d *DAO) CreateSource(ctx context.Context, source *SyncSource) (uint64, error) {
	res, err := d.db.ExecContext(ctx, `
INSERT INTO account_sync_sources (name, protocol, base_url, base_path, admin_key_enc, sync_key_enc, enabled, notes)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		source.Name, source.Protocol, source.BaseURL, source.BasePath, source.AdminKeyEnc, source.SyncKeyEnc, source.Enabled, source.Notes,
	)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return uint64(id), nil
}

func (d *DAO) UpdateSource(ctx context.Context, source *SyncSource, replaceAdminKey bool) error {
	if replaceAdminKey {
		_, err := d.db.ExecContext(ctx, `
UPDATE account_sync_sources
SET name = ?, protocol = ?, base_url = ?, base_path = ?, admin_key_enc = ?, enabled = ?, notes = ?
WHERE id = ? AND deleted_at IS NULL`,
			source.Name, source.Protocol, source.BaseURL, source.BasePath, source.AdminKeyEnc, source.Enabled, source.Notes, source.ID,
		)
		return err
	}
	_, err := d.db.ExecContext(ctx, `
UPDATE account_sync_sources
SET name = ?, protocol = ?, base_url = ?, base_path = ?, enabled = ?, notes = ?
WHERE id = ? AND deleted_at IS NULL`,
		source.Name, source.Protocol, source.BaseURL, source.BasePath, source.Enabled, source.Notes, source.ID,
	)
	return err
}

func (d *DAO) SoftDeleteSource(ctx context.Context, id uint64) error {
	_, err := d.db.ExecContext(ctx, `UPDATE account_sync_sources SET deleted_at = ? WHERE id = ?`, time.Now(), id)
	return err
}

func (d *DAO) GetLocalBySyncIdentity(ctx context.Context, sourceID, remoteID uint64) (*account.Account, error) {
	var row account.Account
	err := d.db.GetContext(ctx, &row, accountWithSourceSelect+`
WHERE a.deleted_at IS NULL
  AND a.sync_source_id = ?
  AND a.sync_source_account_id = ?
LIMIT 1`, sourceID, remoteID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.SourceKind == "" {
		row.SourceKind = account.SourceKindManual
	}
	row.HasRT = row.RefreshTokenEnc.Valid && row.RefreshTokenEnc.String != ""
	row.HasST = row.SessionTokenEnc.Valid && row.SessionTokenEnc.String != ""
	return &row, nil
}

func (d *DAO) GetLocalByID(ctx context.Context, id uint64) (*account.Account, error) {
	var row account.Account
	err := d.db.GetContext(ctx, &row, accountWithSourceSelect+`
WHERE a.deleted_at IS NULL AND a.id = ?
LIMIT 1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, account.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.SourceKind == "" {
		row.SourceKind = account.SourceKindManual
	}
	row.HasRT = row.RefreshTokenEnc.Valid && row.RefreshTokenEnc.String != ""
	row.HasST = row.SessionTokenEnc.Valid && row.SessionTokenEnc.String != ""
	return &row, nil
}

func (d *DAO) GetAnyAccountByEmail(ctx context.Context, email string) (*account.Account, error) {
	var row account.Account
	err := d.db.GetContext(ctx, &row, accountWithSourceSelect+`
WHERE a.deleted_at IS NULL AND a.email = ?
ORDER BY a.id DESC
LIMIT 1`, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.SourceKind == "" {
		row.SourceKind = account.SourceKindManual
	}
	row.HasRT = row.RefreshTokenEnc.Valid && row.RefreshTokenEnc.String != ""
	row.HasST = row.SessionTokenEnc.Valid && row.SessionTokenEnc.String != ""
	return &row, nil
}

func (d *DAO) CreateLocalSyncedAccount(ctx context.Context, input *account.Account) (uint64, error) {
	res, err := d.db.ExecContext(ctx, `
INSERT INTO oai_accounts (
	email, auth_token_enc, refresh_token_enc, session_token_enc, token_expires_at,
	oai_session_id, oai_device_id, client_id, chatgpt_account_id, account_type,
	plan_type, daily_image_quota, status, source_kind, sync_source_id, sync_source_account_id,
	auto_sync_enabled, last_source_sync_at, last_source_sync_error, notes
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.Email,
		input.AuthTokenEnc,
		input.RefreshTokenEnc,
		input.SessionTokenEnc,
		input.TokenExpiresAt,
		input.OAISessionID,
		input.OAIDeviceID,
		input.ClientID,
		input.ChatGPTAccountID,
		input.AccountType,
		input.PlanType,
		input.DailyImageQuota,
		input.Status,
		input.SourceKind,
		input.SyncSourceID,
		input.SyncSourceAccountID,
		input.AutoSyncEnabled,
		input.LastSourceSyncAt,
		input.LastSourceSyncError,
		input.Notes,
	)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return uint64(id), nil
}

func (d *DAO) UpdateLocalSyncedAccount(ctx context.Context, input *account.Account) error {
	_, err := d.db.ExecContext(ctx, `
UPDATE oai_accounts
SET email = ?, auth_token_enc = ?, refresh_token_enc = ?, session_token_enc = ?, token_expires_at = ?,
    client_id = ?, chatgpt_account_id = ?, account_type = ?, plan_type = ?, status = ?, notes = ?,
    last_source_sync_at = ?, last_source_sync_error = ?
WHERE id = ? AND deleted_at IS NULL`,
		input.Email,
		input.AuthTokenEnc,
		input.RefreshTokenEnc,
		input.SessionTokenEnc,
		input.TokenExpiresAt,
		input.ClientID,
		input.ChatGPTAccountID,
		input.AccountType,
		input.PlanType,
		input.Status,
		input.Notes,
		input.LastSourceSyncAt,
		input.LastSourceSyncError,
		input.ID,
	)
	return err
}

func (d *DAO) UpdateLocalSyncedCredentials(ctx context.Context, input *account.Account) error {
	_, err := d.db.ExecContext(ctx, `
UPDATE oai_accounts
SET auth_token_enc = ?, refresh_token_enc = ?, session_token_enc = ?, token_expires_at = ?,
    last_source_sync_at = ?, last_source_sync_error = ?
WHERE id = ? AND deleted_at IS NULL`,
		input.AuthTokenEnc,
		input.RefreshTokenEnc,
		input.SessionTokenEnc,
		input.TokenExpiresAt,
		input.LastSourceSyncAt,
		input.LastSourceSyncError,
		input.ID,
	)
	return err
}

func (d *DAO) UpdateAutoSyncEnabled(ctx context.Context, accountID uint64, enabled bool) error {
	_, err := d.db.ExecContext(ctx, `
UPDATE oai_accounts
SET auto_sync_enabled = ?
WHERE id = ? AND deleted_at IS NULL AND COALESCE(source_kind, 'manual') = 'gpt2api_sync'`,
		enabled, accountID,
	)
	return err
}

func (d *DAO) RecordSourceSyncResult(ctx context.Context, accountID uint64, errMessage string) error {
	_, err := d.db.ExecContext(ctx, `
UPDATE oai_accounts
SET last_source_sync_at = ?, last_source_sync_error = ?
WHERE id = ? AND deleted_at IS NULL`,
		time.Now(), errMessage, accountID,
	)
	return err
}

func (d *DAO) ListSyncedAccounts(ctx context.Context, sourceID uint64, keyword string, offset, limit int) ([]*account.Account, int64, error) {
	baseWhere := `a.deleted_at IS NULL AND COALESCE(a.source_kind, 'manual') = 'gpt2api_sync'`
	args := []any{}
	if sourceID > 0 {
		baseWhere += ` AND a.sync_source_id = ?`
		args = append(args, sourceID)
	}
	if trimmed := strings.TrimSpace(keyword); trimmed != "" {
		baseWhere += ` AND (a.email LIKE ? OR a.notes LIKE ? OR COALESCE(s.name, '') LIKE ?)`
		like := "%" + trimmed + "%"
		args = append(args, like, like, like)
	}

	var total int64
	if err := d.db.GetContext(ctx, &total, `
SELECT COUNT(*)
FROM oai_accounts a
LEFT JOIN account_sync_sources s ON s.id = a.sync_source_id AND s.deleted_at IS NULL
WHERE `+baseWhere, args...); err != nil {
		return nil, 0, err
	}

	rows := make([]*account.Account, 0, limit)
	queryArgs := append(append([]any{}, args...), limit, offset)
	if err := d.db.SelectContext(ctx, &rows, accountWithSourceSelect+`
WHERE `+baseWhere+`
ORDER BY a.id DESC
LIMIT ? OFFSET ?`, queryArgs...); err != nil {
		return nil, 0, err
	}
	for _, row := range rows {
		if row.SourceKind == "" {
			row.SourceKind = account.SourceKindManual
		}
		row.HasRT = row.RefreshTokenEnc.Valid && row.RefreshTokenEnc.String != ""
		row.HasST = row.SessionTokenEnc.Valid && row.SessionTokenEnc.String != ""
	}
	return rows, total, nil
}
