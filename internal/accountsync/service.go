package accountsync

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/432539/gpt2api/internal/account"
	"github.com/432539/gpt2api/pkg/crypto"
)

type Service struct {
	dao        *DAO
	accountSvc *account.Service
	cipher     *crypto.AESGCM
	client     *Client
}

func NewService(dao *DAO, accountSvc *account.Service, cipher *crypto.AESGCM) *Service {
	return &Service{
		dao:        dao,
		accountSvc: accountSvc,
		cipher:     cipher,
		client:     NewClient(),
	}
}

func (s *Service) ListSources(ctx context.Context) ([]*SyncSource, error) {
	return s.dao.ListSources(ctx)
}

func (s *Service) CreateSource(ctx context.Context, input SourceUpsertInput) (*SyncSource, error) {
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.BaseURL) == "" || strings.TrimSpace(input.SyncKey) == "" {
		return nil, errors.New("name、base_url、sync_key 不能为空")
	}
	keyEnc, err := s.cipher.EncryptString(strings.TrimSpace(input.SyncKey))
	if err != nil {
		return nil, err
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	row := &SyncSource{
		Name:       strings.TrimSpace(input.Name),
		BaseURL:    normalizeBaseURL(input.BaseURL),
		SyncKeyEnc: keyEnc,
		Enabled:    enabled,
		Notes:      strings.TrimSpace(input.Notes),
	}
	id, err := s.dao.CreateSource(ctx, row)
	if err != nil {
		return nil, err
	}
	return s.dao.GetSourceByID(ctx, id)
}

func (s *Service) UpdateSource(ctx context.Context, id uint64, input SourceUpsertInput) (*SyncSource, error) {
	row, err := s.dao.GetSourceByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if trimmed := strings.TrimSpace(input.Name); trimmed != "" {
		row.Name = trimmed
	}
	if trimmed := strings.TrimSpace(input.BaseURL); trimmed != "" {
		row.BaseURL = normalizeBaseURL(trimmed)
	}
	row.Notes = strings.TrimSpace(input.Notes)
	if input.Enabled != nil {
		row.Enabled = *input.Enabled
	}
	replaceSyncKey := false
	if trimmed := strings.TrimSpace(input.SyncKey); trimmed != "" {
		keyEnc, err := s.cipher.EncryptString(trimmed)
		if err != nil {
			return nil, err
		}
		row.SyncKeyEnc = keyEnc
		replaceSyncKey = true
	}
	if err := s.dao.UpdateSource(ctx, row, replaceSyncKey); err != nil {
		return nil, err
	}
	return s.dao.GetSourceByID(ctx, id)
}

func (s *Service) DeleteSource(ctx context.Context, id uint64) error {
	return s.dao.SoftDeleteSource(ctx, id)
}

func (s *Service) BuildPreview(ctx context.Context, input PreviewInput) (*PreviewPayload, error) {
	source, syncKey, err := s.getSourceWithKey(ctx, input.SyncSourceID)
	if err != nil {
		return nil, err
	}
	page := input.Page
	if page <= 0 {
		page = 1
	}
	pageSize := input.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	items, total, currentPage, currentPageSize, err := s.client.ListAccounts(ctx, source.BaseURL, syncKey, page, pageSize, input.Keyword)
	if err != nil {
		return nil, err
	}
	result := make([]PreviewItem, 0, len(items))
	for _, remote := range items {
		linked, err := s.dao.GetLocalBySyncIdentity(ctx, source.ID, remote.ID)
		if err != nil {
			return nil, err
		}
		conflict := false
		var conflictRow *account.Account
		if linked == nil && strings.TrimSpace(remote.Email) != "" {
			conflictRow, err = s.dao.GetAnyAccountByEmail(ctx, strings.TrimSpace(remote.Email))
			if err != nil {
				return nil, err
			}
			conflict = conflictRow != nil
		}
		status := resolvePreviewStatus(linked != nil, conflict)
		item := PreviewItem{
			Remote:     remote,
			Status:     status,
			SourceName: source.Name,
		}
		if linked != nil {
			item.LocalAccountID = linked.ID
			item.LocalEmail = linked.Email
		} else if conflictRow != nil {
			item.LocalAccountID = conflictRow.ID
			item.LocalEmail = conflictRow.Email
		}
		result = append(result, item)
	}

	return &PreviewPayload{
		Source:   source,
		List:     result,
		Total:    total,
		Page:     currentPage,
		PageSize: currentPageSize,
	}, nil
}

func (s *Service) ApplyPreview(ctx context.Context, input ApplyInput) (*ApplyResult, error) {
	if input.SyncSourceID == 0 {
		return nil, errors.New("sync_source_id 不能为空")
	}
	if len(input.AccountIDs) == 0 {
		return nil, errors.New("account_ids 不能为空")
	}
	source, syncKey, err := s.getSourceWithKey(ctx, input.SyncSourceID)
	if err != nil {
		return nil, err
	}
	remoteRows, err := s.client.PullAccounts(ctx, source.BaseURL, syncKey, input.AccountIDs)
	if err != nil {
		return nil, err
	}
	result := &ApplyResult{
		Items: make([]ApplyResultItem, 0, len(remoteRows)),
	}
	for _, remote := range remoteRows {
		item, created, updated, err := s.applyRemoteAccount(ctx, source, remote, false)
		if err != nil {
			return nil, err
		}
		if created {
			result.Created++
		}
		if updated {
			result.Updated++
		}
		if item.Status == "skipped" {
			result.Skipped++
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (s *Service) ListSyncedAccounts(ctx context.Context, sourceID uint64, keyword string, page, pageSize int) ([]*account.Account, int64, int, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	rows, total, err := s.dao.ListSyncedAccounts(ctx, sourceID, keyword, (page-1)*pageSize, pageSize)
	return rows, total, page, pageSize, err
}

func (s *Service) UpdateAutoSync(ctx context.Context, accountID uint64, enabled bool) (*account.Account, error) {
	if err := s.dao.UpdateAutoSyncEnabled(ctx, accountID, enabled); err != nil {
		return nil, err
	}
	return s.dao.GetLocalByID(ctx, accountID)
}

func (s *Service) ResyncAccount(ctx context.Context, accountID uint64) (*account.Account, error) {
	ok, err := s.resyncAccount(ctx, accountID, false)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("账号不属于同步来源或来源不可用")
	}
	return s.dao.GetLocalByID(ctx, accountID)
}

func (s *Service) TryAutoSyncAccount(ctx context.Context, accountID uint64, reason string) (bool, error) {
	return s.resyncAccount(ctx, accountID, true)
}

func (s *Service) resyncAccount(ctx context.Context, accountID uint64, credentialsOnly bool) (bool, error) {
	local, err := s.dao.GetLocalByID(ctx, accountID)
	if err != nil {
		return false, err
	}
	if local.SourceKind != account.SourceKindGPT2APISync || !local.SyncSourceID.Valid || !local.SyncSourceAccountID.Valid {
		return false, nil
	}
	source, syncKey, err := s.getSourceWithKey(ctx, uint64(local.SyncSourceID.Int64))
	if err != nil {
		_ = s.dao.RecordSourceSyncResult(ctx, accountID, err.Error())
		return false, err
	}
	remoteRows, err := s.client.PullAccounts(ctx, source.BaseURL, syncKey, []uint64{uint64(local.SyncSourceAccountID.Int64)})
	if err != nil {
		_ = s.dao.RecordSourceSyncResult(ctx, accountID, err.Error())
		return false, err
	}
	if len(remoteRows) == 0 {
		_ = s.dao.RecordSourceSyncResult(ctx, accountID, "上游未返回目标账号")
		return false, errors.New("上游未返回目标账号")
	}
	_, _, _, err = s.applyRemoteAccount(ctx, source, remoteRows[0], credentialsOnly)
	if err != nil {
		_ = s.dao.RecordSourceSyncResult(ctx, accountID, err.Error())
		return false, err
	}
	return true, nil
}

func (s *Service) applyRemoteAccount(ctx context.Context, source *SyncSource, remote UpstreamPulledAccount, credentialsOnly bool) (ApplyResultItem, bool, bool, error) {
	item := ApplyResultItem{
		RemoteAccountID: remote.ID,
		Email:           strings.TrimSpace(remote.Email),
	}

	linked, err := s.dao.GetLocalBySyncIdentity(ctx, source.ID, remote.ID)
	if err != nil {
		return item, false, false, err
	}
	if linked == nil {
		conflict, err := s.dao.GetAnyAccountByEmail(ctx, item.Email)
		if err != nil {
			return item, false, false, err
		}
		if conflict != nil {
			item.Status = "skipped"
			item.LocalAccountID = conflict.ID
			item.Reason = "email_conflict"
			return item, false, false, nil
		}
	}

	authEnc, refreshEnc, sessionEnc, tokenExpiresAt, err := s.encryptRemoteSecrets(remote)
	if err != nil {
		return item, false, false, err
	}
	now := sql.NullTime{Time: time.Now(), Valid: true}

	if linked == nil {
		row := &account.Account{
			Email:               item.Email,
			AuthTokenEnc:        authEnc,
			RefreshTokenEnc:     refreshEnc,
			SessionTokenEnc:     sessionEnc,
			TokenExpiresAt:      tokenExpiresAt,
			OAISessionID:        "",
			OAIDeviceID:         uuid.NewString(),
			ClientID:            firstNonEmpty(strings.TrimSpace(remote.ClientID), "app_EMoamEEZ73f0CkXaXp7hrann"),
			ChatGPTAccountID:    strings.TrimSpace(remote.ChatGPTAccountID),
			AccountType:         firstNonEmpty(strings.TrimSpace(remote.AccountType), "codex"),
			PlanType:            firstNonEmpty(strings.TrimSpace(remote.PlanType), "plus"),
			DailyImageQuota:     100,
			Status:              firstNonEmpty(strings.TrimSpace(remote.Status), account.StatusHealthy),
			SourceKind:          account.SourceKindGPT2APISync,
			SyncSourceID:        sql.NullInt64{Int64: int64(source.ID), Valid: true},
			SyncSourceAccountID: sql.NullInt64{Int64: int64(remote.ID), Valid: true},
			AutoSyncEnabled:     false,
			LastSourceSyncAt:    now,
			LastSourceSyncError: "",
			Notes:               strings.TrimSpace(remote.Notes),
		}
		id, err := s.dao.CreateLocalSyncedAccount(ctx, row)
		if err != nil {
			return item, false, false, err
		}
		item.Status = "created"
		item.LocalAccountID = id
		return item, true, false, nil
	}

	linked.AuthTokenEnc = authEnc
	linked.RefreshTokenEnc = refreshEnc
	linked.SessionTokenEnc = sessionEnc
	linked.TokenExpiresAt = tokenExpiresAt
	linked.LastSourceSyncAt = now
	linked.LastSourceSyncError = ""
	if !credentialsOnly {
		linked.Email = item.Email
		linked.ClientID = firstNonEmpty(strings.TrimSpace(remote.ClientID), linked.ClientID, "app_EMoamEEZ73f0CkXaXp7hrann")
		linked.ChatGPTAccountID = firstNonEmpty(strings.TrimSpace(remote.ChatGPTAccountID), linked.ChatGPTAccountID)
		linked.AccountType = firstNonEmpty(strings.TrimSpace(remote.AccountType), linked.AccountType, "codex")
		linked.PlanType = firstNonEmpty(strings.TrimSpace(remote.PlanType), linked.PlanType, "plus")
		linked.Status = firstNonEmpty(strings.TrimSpace(remote.Status), linked.Status, account.StatusHealthy)
		linked.Notes = strings.TrimSpace(remote.Notes)
		if err := s.dao.UpdateLocalSyncedAccount(ctx, linked); err != nil {
			return item, false, false, err
		}
	} else {
		if err := s.dao.UpdateLocalSyncedCredentials(ctx, linked); err != nil {
			return item, false, false, err
		}
	}
	item.Status = "updated"
	item.LocalAccountID = linked.ID
	return item, false, true, nil
}

func (s *Service) getSourceWithKey(ctx context.Context, sourceID uint64) (*SyncSource, string, error) {
	source, err := s.dao.GetSourceByID(ctx, sourceID)
	if err != nil {
		return nil, "", err
	}
	if !source.Enabled {
		return nil, "", errors.New("同步来源已禁用")
	}
	syncKey, err := s.cipher.DecryptString(source.SyncKeyEnc)
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(syncKey) == "" {
		return nil, "", errors.New("同步来源缺少 sync key")
	}
	return source, syncKey, nil
}

func (s *Service) encryptRemoteSecrets(remote UpstreamPulledAccount) (string, sql.NullString, sql.NullString, sql.NullTime, error) {
	authEnc, err := s.cipher.EncryptString(strings.TrimSpace(remote.AuthToken))
	if err != nil {
		return "", sql.NullString{}, sql.NullString{}, sql.NullTime{}, err
	}

	var refreshEnc sql.NullString
	if trimmed := strings.TrimSpace(remote.RefreshToken); trimmed != "" {
		value, err := s.cipher.EncryptString(trimmed)
		if err != nil {
			return "", sql.NullString{}, sql.NullString{}, sql.NullTime{}, err
		}
		refreshEnc = sql.NullString{String: value, Valid: true}
	}

	var sessionEnc sql.NullString
	if trimmed := strings.TrimSpace(remote.SessionToken); trimmed != "" {
		value, err := s.cipher.EncryptString(trimmed)
		if err != nil {
			return "", sql.NullString{}, sql.NullString{}, sql.NullTime{}, err
		}
		sessionEnc = sql.NullString{String: value, Valid: true}
	}

	var expires sql.NullTime
	if trimmed := strings.TrimSpace(remote.TokenExpiresAt); trimmed != "" {
		if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
			expires = sql.NullTime{Time: parsed, Valid: true}
		}
	}
	if !expires.Valid {
		if parsed := parseJWTExp(strings.TrimSpace(remote.AuthToken)); !parsed.IsZero() {
			expires = sql.NullTime{Time: parsed, Valid: true}
		}
	}
	return authEnc, refreshEnc, sessionEnc, expires, nil
}

func normalizeBaseURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseJWTExp(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return time.Now().Add(24 * time.Hour)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return time.Now().Add(24 * time.Hour)
		}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil || claims.Exp == 0 {
		return time.Now().Add(24 * time.Hour)
	}
	return time.Unix(claims.Exp, 0)
}
