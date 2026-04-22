package accountsync

import (
	"strconv"

	"github.com/gin-gonic/gin"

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
