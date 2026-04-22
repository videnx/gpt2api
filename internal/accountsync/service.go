package accountsync

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/432539/gpt2api/internal/account"
	"github.com/432539/gpt2api/pkg/crypto"
)

type Service struct {
	dao          *DAO
	accountSvc   *account.Service
	cipher       *crypto.AESGCM
	client       *Client
	cacheMu      sync.RWMutex
	previewCache map[uint64]map[uint64]UpstreamAccountItem
}

func NewService(dao *DAO, accountSvc *account.Service, cipher *crypto.AESGCM) *Service {
	return &Service{
		dao:          dao,
		accountSvc:   accountSvc,
		cipher:       cipher,
		client:       NewClient(),
		previewCache: map[uint64]map[uint64]UpstreamAccountItem{},
	}
}

func (s *Service) ListSources(ctx context.Context) ([]*SyncSource, error) {
	return s.dao.ListSources(ctx)
}

func (s *Service) CreateSource(ctx context.Context, input SourceUpsertInput) (*SyncSource, error) {
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.BaseURL) == "" || strings.TrimSpace(input.AdminKey) == "" {
		return nil, errors.New("name、base_url、admin_key 不能为空")
	}

	adminKeyEnc, err := s.cipher.EncryptString(strings.TrimSpace(input.AdminKey))
	if err != nil {
		return nil, err
	}

	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	row := &SyncSource{
		Name:        strings.TrimSpace(input.Name),
		Protocol:    SourceProtocolSub2APIAdmin,
		BaseURL:     normalizeBaseURL(input.BaseURL),
		BasePath:    "/api/v1",
		AdminKeyEnc: adminKeyEnc,
		Enabled:     enabled,
		Notes:       strings.TrimSpace(input.Notes),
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
	row.Protocol = SourceProtocolSub2APIAdmin
	row.BasePath = "/api/v1"
	row.Notes = strings.TrimSpace(input.Notes)
	if input.Enabled != nil {
		row.Enabled = *input.Enabled
	}

	replaceAdminKey := false
	if trimmed := strings.TrimSpace(input.AdminKey); trimmed != "" {
		adminKeyEnc, err := s.cipher.EncryptString(trimmed)
		if err != nil {
			return nil, err
		}
		row.AdminKeyEnc = adminKeyEnc
		replaceAdminKey = true
	}

	if err := s.dao.UpdateSource(ctx, row, replaceAdminKey); err != nil {
		return nil, err
	}
	return s.dao.GetSourceByID(ctx, id)
}

func (s *Service) DeleteSource(ctx context.Context, id uint64) error {
	return s.dao.SoftDeleteSource(ctx, id)
}

func (s *Service) BuildPreview(ctx context.Context, input PreviewInput) (*PreviewPayload, error) {
	source, adminKey, err := s.getSourceWithKey(ctx, input.SyncSourceID)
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

	var items []UpstreamAccountItem
	var total int64
	var currentPage int
	var currentPageSize int
	if strings.TrimSpace(input.Keyword) == "" {
		items, total, currentPage, currentPageSize, err = s.client.ListAccounts(
			ctx,
			source.BaseURL,
			source.BasePath,
			adminKey,
			page,
			pageSize,
			input.Keyword,
		)
	} else {
		items, total, currentPage, currentPageSize, err = s.listFilteredPreviewAccounts(
			ctx,
			source,
			adminKey,
			input.Keyword,
			page,
			pageSize,
		)
	}
	if err != nil {
		return nil, err
	}
	s.storePreviewCache(source.ID, items)

	result := make([]PreviewItem, 0, len(items))
	for _, remote := range items {
		remoteEmail := strings.TrimSpace(remote.Email())
		hasAccessToken := remote.HasAccessToken()
		hasEmail := remoteEmail != ""

		linked, err := s.dao.GetLocalBySyncIdentity(ctx, source.ID, remote.ID)
		if err != nil {
			return nil, err
		}

		conflict := false
		var conflictRow *account.Account
		if linked == nil && hasAccessToken && hasEmail {
			conflictRow, err = s.dao.GetAnyAccountByEmail(ctx, remoteEmail)
			if err != nil {
				return nil, err
			}
			conflict = conflictRow != nil
		}

		status := resolvePreviewStatus(linked != nil, conflict, hasAccessToken, hasEmail)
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

func (s *Service) listFilteredPreviewAccounts(
	ctx context.Context,
	source *SyncSource,
	adminKey string,
	keyword string,
	page int,
	pageSize int,
) ([]UpstreamAccountItem, int64, int, int, error) {
	const upstreamPageSize = 200

	matches := make([]UpstreamAccountItem, 0, upstreamPageSize)
	upstreamPage := 1
	for {
		rows, total, currentPage, currentPageSize, err := s.client.ListAccounts(
			ctx,
			source.BaseURL,
			source.BasePath,
			adminKey,
			upstreamPage,
			upstreamPageSize,
			keyword,
		)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		for _, row := range rows {
			if matchesPreviewKeyword(row, keyword) {
				matches = append(matches, row)
			}
		}
		if len(rows) == 0 || int64(currentPage*currentPageSize) >= total {
			break
		}
		upstreamPage++
	}

	items, total, currentPage, currentPageSize := paginatePreviewItems(matches, page, pageSize)
	return items, total, currentPage, currentPageSize, nil
}

func (s *Service) ApplyPreview(ctx context.Context, input ApplyInput) (*ApplyResult, error) {
	if input.SyncSourceID == 0 {
		return nil, errors.New("sync_source_id 不能为空")
	}
	if len(input.AccountIDs) == 0 {
		return nil, errors.New("account_ids 不能为空")
	}

	source, adminKey, err := s.getSourceWithKey(ctx, input.SyncSourceID)
	if err != nil {
		return nil, err
	}

	remoteRows := s.loadPreviewCache(input.SyncSourceID, input.AccountIDs)
	if len(remoteRows) != len(input.AccountIDs) {
		remoteRows, err = s.fetchAccountsByIDs(ctx, source, adminKey, input.AccountIDs, "")
		if err != nil {
			return nil, err
		}
		s.storePreviewCache(source.ID, remoteRows)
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

func (s *Service) TryAutoSyncAccount(ctx context.Context, accountID uint64, _ string) (bool, error) {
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

	source, adminKey, err := s.getSourceWithKey(ctx, uint64(local.SyncSourceID.Int64))
	if err != nil {
		_ = s.dao.RecordSourceSyncResult(ctx, accountID, err.Error())
		return false, err
	}

	targetID := uint64(local.SyncSourceAccountID.Int64)
	remoteRows := s.loadPreviewCache(source.ID, []uint64{targetID})
	if len(remoteRows) == 0 {
		remoteRows, err = s.fetchAccountsByIDs(ctx, source, adminKey, []uint64{targetID}, local.Email)
		if err != nil {
			_ = s.dao.RecordSourceSyncResult(ctx, accountID, err.Error())
			return false, err
		}
		s.storePreviewCache(source.ID, remoteRows)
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

func (s *Service) applyRemoteAccount(ctx context.Context, source *SyncSource, remote UpstreamAccountItem, credentialsOnly bool) (ApplyResultItem, bool, bool, error) {
	item := ApplyResultItem{
		RemoteAccountID: remote.ID,
		Email:           strings.TrimSpace(remote.Email()),
	}
	if !remote.HasAccessToken() {
		item.Status = "skipped"
		item.Reason = PreviewStatusMissingToken
		return item, false, false, nil
	}
	if item.Email == "" {
		item.Status = "skipped"
		item.Reason = PreviewStatusMissingEmail
		return item, false, false, nil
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
			ClientID:            firstNonEmpty(strings.TrimSpace(remote.Credentials.ClientID), "app_EMoamEEZ73f0CkXaXp7hrann"),
			ChatGPTAccountID:    "",
			AccountType:         firstNonEmpty(strings.TrimSpace(remote.Type), "oauth"),
			PlanType:            firstNonEmpty(strings.TrimSpace(remote.Credentials.PlanType), "plus"),
			DailyImageQuota:     100,
			Status:              normalizeSyncedAccountStatus(remote.Status),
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
		linked.ClientID = firstNonEmpty(strings.TrimSpace(remote.Credentials.ClientID), linked.ClientID, "app_EMoamEEZ73f0CkXaXp7hrann")
		linked.AccountType = firstNonEmpty(strings.TrimSpace(remote.Type), linked.AccountType, "oauth")
		linked.PlanType = firstNonEmpty(strings.TrimSpace(remote.Credentials.PlanType), linked.PlanType, "plus")
		linked.Status = normalizeSyncedAccountStatus(firstNonEmpty(strings.TrimSpace(remote.Status), linked.Status, account.StatusHealthy))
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

	adminKeyEnc := source.AdminKeyEnc
	if strings.TrimSpace(adminKeyEnc) == "" {
		adminKeyEnc = source.SyncKeyEnc
	}
	adminKey, err := s.cipher.DecryptString(adminKeyEnc)
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(adminKey) == "" {
		return nil, "", errors.New("同步来源缺少 admin key")
	}
	if strings.TrimSpace(source.Protocol) == "" {
		source.Protocol = SourceProtocolSub2APIAdmin
	}
	if strings.TrimSpace(source.BasePath) == "" {
		source.BasePath = "/api/v1"
	}
	return source, adminKey, nil
}

func (s *Service) encryptRemoteSecrets(remote UpstreamAccountItem) (string, sql.NullString, sql.NullString, sql.NullTime, error) {
	authEnc, err := s.cipher.EncryptString(strings.TrimSpace(remote.Credentials.AccessToken))
	if err != nil {
		return "", sql.NullString{}, sql.NullString{}, sql.NullTime{}, err
	}

	var refreshEnc sql.NullString
	if trimmed := strings.TrimSpace(remote.Credentials.RefreshToken); trimmed != "" {
		value, err := s.cipher.EncryptString(trimmed)
		if err != nil {
			return "", sql.NullString{}, sql.NullString{}, sql.NullTime{}, err
		}
		refreshEnc = sql.NullString{String: value, Valid: true}
	}

	var sessionEnc sql.NullString

	var expires sql.NullTime
	if trimmed := strings.TrimSpace(string(remote.Credentials.ExpiresAt)); trimmed != "" {
		if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
			expires = sql.NullTime{Time: parsed, Valid: true}
		}
	}
	if !expires.Valid {
		if parsed := parseJWTExp(strings.TrimSpace(remote.Credentials.AccessToken)); !parsed.IsZero() {
			expires = sql.NullTime{Time: parsed, Valid: true}
		}
	}
	return authEnc, refreshEnc, sessionEnc, expires, nil
}

func (s *Service) storePreviewCache(sourceID uint64, items []UpstreamAccountItem) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	rows := make(map[uint64]UpstreamAccountItem, len(items))
	for _, item := range items {
		rows[item.ID] = item
	}
	s.previewCache[sourceID] = rows
}

func (s *Service) loadPreviewCache(sourceID uint64, ids []uint64) []UpstreamAccountItem {
	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()
	rows := s.previewCache[sourceID]
	if len(rows) == 0 {
		return nil
	}
	items := make([]UpstreamAccountItem, 0, len(ids))
	for _, id := range ids {
		item, ok := rows[id]
		if !ok {
			return nil
		}
		items = append(items, item)
	}
	return items
}

func (s *Service) fetchAccountsByIDs(
	ctx context.Context,
	source *SyncSource,
	adminKey string,
	ids []uint64,
	keyword string,
) ([]UpstreamAccountItem, error) {
	remaining := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		remaining[id] = struct{}{}
	}

	items := make([]UpstreamAccountItem, 0, len(ids))
	page := 1
	pageSize := 100
	for len(remaining) > 0 {
		rows, total, currentPage, currentPageSize, err := s.client.ListAccounts(
			ctx,
			source.BaseURL,
			source.BasePath,
			adminKey,
			page,
			pageSize,
			keyword,
		)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if _, ok := remaining[row.ID]; ok {
				items = append(items, row)
				delete(remaining, row.ID)
			}
		}
		if int64(currentPage*currentPageSize) >= total || len(rows) == 0 {
			break
		}
		page++
	}
	return items, nil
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

func matchesPreviewKeyword(item UpstreamAccountItem, keyword string) bool {
	needle := strings.ToLower(strings.TrimSpace(keyword))
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(item.Name), needle) ||
		strings.Contains(strings.ToLower(strings.TrimSpace(item.Email())), needle) ||
		strings.Contains(strings.ToLower(strings.TrimSpace(item.Notes)), needle)
}

func paginatePreviewItems(items []UpstreamAccountItem, page int, pageSize int) ([]UpstreamAccountItem, int64, int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	total := int64(len(items))
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []UpstreamAccountItem{}, total, page, pageSize
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total, page, pageSize
}

func normalizeSyncedAccountStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "healthy", "active":
		return account.StatusHealthy
	case "warned":
		return account.StatusWarned
	case "throttled":
		return account.StatusThrottled
	case "suspicious":
		return account.StatusSuspicious
	case "dead", "disabled", "inactive", "expired", "invalid":
		return account.StatusDead
	default:
		return account.StatusHealthy
	}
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

var _ account.SourceSyncRecoverer = (*Service)(nil)
