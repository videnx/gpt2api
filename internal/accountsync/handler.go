package accountsync

import (
	"crypto/subtle"
	"database/sql"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/432539/gpt2api/internal/account"
	"github.com/432539/gpt2api/pkg/resp"
)

type AdminHandler struct {
	svc *Service
}

func NewAdminHandler(svc *Service) *AdminHandler { return &AdminHandler{svc: svc} }

func (h *AdminHandler) ListSources(c *gin.Context) {
	rows, err := h.svc.ListSources(c.Request.Context())
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, gin.H{"items": rows, "total": len(rows)})
}

func (h *AdminHandler) CreateSource(c *gin.Context) {
	var input SourceUpsertInput
	if err := c.ShouldBindJSON(&input); err != nil {
		resp.BadRequest(c, err.Error())
		return
	}
	row, err := h.svc.CreateSource(c.Request.Context(), input)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, row)
}

func (h *AdminHandler) UpdateSource(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var input SourceUpsertInput
	if err := c.ShouldBindJSON(&input); err != nil {
		resp.BadRequest(c, err.Error())
		return
	}
	row, err := h.svc.UpdateSource(c.Request.Context(), id, input)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, row)
}

func (h *AdminHandler) DeleteSource(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := h.svc.DeleteSource(c.Request.Context(), id); err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, gin.H{"deleted": id})
}

func (h *AdminHandler) Preview(c *gin.Context) {
	var input PreviewInput
	if err := c.ShouldBindJSON(&input); err != nil {
		resp.BadRequest(c, err.Error())
		return
	}
	payload, err := h.svc.BuildPreview(c.Request.Context(), input)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, payload)
}

func (h *AdminHandler) Apply(c *gin.Context) {
	var input ApplyInput
	if err := c.ShouldBindJSON(&input); err != nil {
		resp.BadRequest(c, err.Error())
		return
	}
	payload, err := h.svc.ApplyPreview(c.Request.Context(), input)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, payload)
}

func (h *AdminHandler) ListSyncedAccounts(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	sourceID, _ := strconv.ParseUint(c.Query("sync_source_id"), 10, 64)
	rows, total, currentPage, currentPageSize, err := h.svc.ListSyncedAccounts(
		c.Request.Context(),
		sourceID,
		c.Query("keyword"),
		page,
		pageSize,
	)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, gin.H{
		"list":      rows,
		"total":     total,
		"page":      currentPage,
		"page_size": currentPageSize,
	})
}

func (h *AdminHandler) ResyncAccount(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	row, err := h.svc.ResyncAccount(c.Request.Context(), id)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, row)
}

func (h *AdminHandler) UpdateAutoSync(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		resp.BadRequest(c, err.Error())
		return
	}
	row, err := h.svc.UpdateAutoSync(c.Request.Context(), id, body.Enabled)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	resp.OK(c, row)
}

type SyncAPIHandler struct {
	accountSvc *account.Service
}

func NewSyncAPIHandler(accountSvc *account.Service) *SyncAPIHandler {
	return &SyncAPIHandler{accountSvc: accountSvc}
}

func (h *SyncAPIHandler) ListAccounts(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	rows, total, err := h.accountSvc.List(c.Request.Context(), "", c.Query("keyword"), (page-1)*pageSize, pageSize)
	if err != nil {
		resp.Internal(c, err.Error())
		return
	}
	items := make([]UpstreamAccountItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, UpstreamAccountItem{
			ID:               row.ID,
			Email:            row.Email,
			ClientID:         row.ClientID,
			ChatGPTAccountID: row.ChatGPTAccountID,
			AccountType:      row.AccountType,
			PlanType:         row.PlanType,
			Status:           row.Status,
			Notes:            row.Notes,
			HasRT:            row.HasRT,
			HasST:            row.HasST,
			TokenExpiresAt:   formatNullTime(row.TokenExpiresAt),
			UpdatedAt:        row.UpdatedAt.Format(timeLayoutRFC3339),
		})
	}
	resp.OK(c, gin.H{
		"list":      items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *SyncAPIHandler) PullAccounts(c *gin.Context) {
	var body struct {
		AccountIDs []uint64 `json:"account_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		resp.BadRequest(c, err.Error())
		return
	}
	items := make([]UpstreamPulledAccount, 0, len(body.AccountIDs))
	for _, accountID := range body.AccountIDs {
		row, err := h.accountSvc.Get(c.Request.Context(), accountID)
		if err != nil {
			resp.Internal(c, err.Error())
			return
		}
		secrets, err := h.accountSvc.GetSecrets(c.Request.Context(), accountID)
		if err != nil {
			resp.Internal(c, err.Error())
			return
		}
		items = append(items, UpstreamPulledAccount{
			ID:               row.ID,
			Email:            row.Email,
			ClientID:         row.ClientID,
			ChatGPTAccountID: row.ChatGPTAccountID,
			AccountType:      row.AccountType,
			PlanType:         row.PlanType,
			Status:           row.Status,
			Notes:            row.Notes,
			TokenExpiresAt:   formatNullTime(row.TokenExpiresAt),
			AuthToken:        secrets.AuthToken,
			RefreshToken:     secrets.RefreshToken,
			SessionToken:     secrets.SessionToken,
		})
	}
	resp.OK(c, gin.H{"items": items})
}

type SyncAPISettings interface {
	AccountSyncAPIEnabled() bool
	AccountSyncAPIKey() string
}

func SyncAPIAuth(settingsSvc SyncAPISettings) gin.HandlerFunc {
	return func(c *gin.Context) {
		if settingsSvc == nil || !settingsSvc.AccountSyncAPIEnabled() {
			resp.Forbidden(c, "sync api disabled")
			return
		}
		expected := strings.TrimSpace(settingsSvc.AccountSyncAPIKey())
		provided := strings.TrimSpace(c.GetHeader("X-Account-Sync-Key"))
		if expected == "" || provided == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
			resp.Unauthorized(c, "invalid sync key")
			return
		}
		c.Next()
	}
}

const (
	timeLayoutRFC3339 = "2006-01-02T15:04:05Z07:00"
)

func formatNullTime(value sql.NullTime) string {
	if !value.Valid {
		return ""
	}
	return value.Time.Format(timeLayoutRFC3339)
}

var _ account.SourceSyncRecoverer = (*Service)(nil)
