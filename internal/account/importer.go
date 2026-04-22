package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ImportSource 代表一条待导入记录,来自任意一种 JSON 格式。
type ImportSource struct {
	// 必填
	AccessToken string
	Email       string

	// 可选
	RefreshToken     string
	SessionToken     string // 从 cookie 里提取的 __Secure-next-auth.session-token
	ClientID         string
	ChatGPTAccountID string
	AccountType      string // codex / chatgpt
	ExpiredAt        time.Time
	Name             string // sub2api 里的 name 字段(当 email 缺失时退化为 email)
	ProxyKey         string
}

// ImportProxy 代表 sub2api 导出里的单条代理定义。
type ImportProxy struct {
	Key      string
	Name     string
	Scheme   string
	Host     string
	Port     int
	Username string
	Password string
	Enabled  bool
}

// ImportBundle 是一次 JSON 解析得到的账号+代理集合。
type ImportBundle struct {
	Items   []ImportSource
	Proxies []ImportProxy
}

// ImportLineResult 返回给前端,每条记录处理结果。
type ImportLineResult struct {
	Index  int    `json:"index"`
	Email  string `json:"email"`
	Status string `json:"status"` // created / updated / skipped / failed
	Reason string `json:"reason,omitempty"`
	ID     uint64 `json:"id,omitempty"`
}

// ImportSummary 整体统计。
type ImportSummary struct {
	Total   int                `json:"total"`
	Created int                `json:"created"`
	Updated int                `json:"updated"`
	Skipped int                `json:"skipped"`
	Failed  int                `json:"failed"`
	Results []ImportLineResult `json:"results"`
}

// ImportOptions 批量导入选项。
type ImportOptions struct {
	// UpdateExisting 为 true 时 email 已存在则更新 token;false 则 skipped。
	UpdateExisting bool
	// DefaultClientID 当记录里没有 client_id 时填充的值。
	DefaultClientID string
	// DefaultProxyID 新建账号时默认绑定的代理 id(0 = 不绑)。
	DefaultProxyID uint64
	// ProxyIDsByKey 是从文件 proxy_key 解析出的代理映射。
	ProxyIDsByKey map[string]uint64
	// BatchSize 分批 commit 的大小(仅用于让出 CPU,每批做一次 context check)。默认 200。
	BatchSize int
}

// ParseJSONBlob 尝试把用户上传的文本解析成 ImportSource 列表。
// 同时兼容以下输入:
//  1. 顶层是对象且含 `accounts` 数组 → sub2api 多账号导出
//  2. 顶层是对象且含 `access_token` / `accessToken` → 单账号 token_xxx.json
//  3. 顶层是数组,每个元素同 (1)/(2) 的单个对象
//  4. 多个 JSON 文本用换行/空行分隔(JSONL)
func ParseJSONBlob(raw string) ([]ImportSource, error) {
	bundle, err := ParseImportBundle(raw)
	if err != nil {
		return nil, err
	}
	return bundle.Items, nil
}

// ParseImportBundle 解析账号导入原文,并尽量保留 sub2api 文件里的代理定义。
func ParseImportBundle(raw string) (*ImportBundle, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("输入为空")
	}
	// 先尝试整体解析
	if bundle, err := parseSingleBundle(raw); err == nil && len(bundle.Items) > 0 {
		return bundle, nil
	}
	// 再尝试 JSONL
	all := &ImportBundle{}
	var firstErr error
	dec := json.NewDecoder(strings.NewReader(raw))
	for {
		var one json.RawMessage
		if err := dec.Decode(&one); err != nil {
			if err == io.EOF {
				break
			}
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		bundle, err := parseSingleBundle(string(one))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		all.Items = append(all.Items, bundle.Items...)
		all.Proxies = append(all.Proxies, bundle.Proxies...)
	}
	if len(all.Items) == 0 {
		if firstErr == nil {
			firstErr = errors.New("无法识别的 JSON 格式")
		}
		return nil, firstErr
	}
	return all, nil
}

func parseSingleBundle(s string) (*ImportBundle, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("空 JSON")
	}
	// 1) 数组
	if s[0] == '[' {
		var arr []json.RawMessage
		if err := json.Unmarshal([]byte(s), &arr); err != nil {
			return nil, fmt.Errorf("解析 JSON 数组失败:%w", err)
		}
		all := &ImportBundle{}
		for _, item := range arr {
			bundle, err := parseSingleBundle(string(item))
			if err != nil {
				continue
			}
			all.Items = append(all.Items, bundle.Items...)
			all.Proxies = append(all.Proxies, bundle.Proxies...)
		}
		return all, nil
	}
	// 2) 对象
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &obj); err != nil {
		return nil, fmt.Errorf("解析 JSON 对象失败:%w", err)
	}

	// Format A: 有 accounts 数组
	if v, ok := obj["accounts"]; ok {
		out := &ImportBundle{}
		var accs []subAPIAccount
		if err := json.Unmarshal(v, &accs); err == nil {
			for _, a := range accs {
				src, ok := a.toSource()
				if ok {
					out.Items = append(out.Items, src)
				}
			}
			if pv, ok := obj["proxies"]; ok {
				var proxies []subAPIProxy
				if err := json.Unmarshal(pv, &proxies); err == nil {
					for _, p := range proxies {
						ip, ok := p.toImportProxy()
						if ok {
							out.Proxies = append(out.Proxies, ip)
						}
					}
				}
			}
			return out, nil
		}
	}

	// Format B: 单账号 token_xxx.json(扁平对象)
	if _, has := obj["access_token"]; has {
		var b tokenFileB
		if err := json.Unmarshal([]byte(s), &b); err != nil {
			return nil, fmt.Errorf("解析 token 文件失败:%w", err)
		}
		src, ok := b.toSource()
		if !ok {
			return nil, errors.New("token 文件缺少必要字段")
		}
		return &ImportBundle{Items: []ImportSource{src}}, nil
	}
	// 兼容 accessToken(驼峰)
	if _, has := obj["accessToken"]; has {
		var b tokenFileB
		// 同名 camelCase 字段也走 tokenFileB;json tag 都用 snake_case
		// 这里用一个临时结构
		var camel struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
			Email        string `json:"email"`
			AccountID    string `json:"account_id"`
			Type         string `json:"type"`
			ClientID     string `json:"client_id"`
			Expired      string `json:"expires"`
		}
		if err := json.Unmarshal([]byte(s), &camel); err != nil {
			return nil, err
		}
		b.AccessToken = camel.AccessToken
		b.RefreshToken = camel.RefreshToken
		b.Email = camel.Email
		b.AccountID = camel.AccountID
		b.Type = camel.Type
		b.ClientID = camel.ClientID
		b.Expired = camel.Expired
		src, ok := b.toSource()
		if !ok {
			return nil, errors.New("token 文件缺少必要字段")
		}
		return &ImportBundle{Items: []ImportSource{src}}, nil
	}

	return nil, errors.New("未识别的 JSON 结构(既不是 sub2api 也不是 token 文件)")
}

// sub2api 的 account 结构片段。
type subAPIAccount struct {
	Name        string `json:"name"`
	Platform    string `json:"platform"`
	Type        string `json:"type"`
	Credentials struct {
		AccessToken      string `json:"access_token"`
		RefreshToken     string `json:"refresh_token"`
		SessionToken     string `json:"session_token"`
		ClientID         string `json:"client_id"`
		ChatGPTAccountID string `json:"chatgpt_account_id"`
		Email            string `json:"email"`
	} `json:"credentials"`
	Extra struct {
		Email string `json:"email"`
	} `json:"extra"`
	ProxyKey string `json:"proxy_key"`
}

// sub2api 的 proxy 结构片段。
type subAPIProxy struct {
	ProxyKey string `json:"proxy_key"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	Status   string `json:"status"`
}

func (a subAPIAccount) toSource() (ImportSource, bool) {
	src := ImportSource{
		AccessToken:      a.Credentials.AccessToken,
		RefreshToken:     a.Credentials.RefreshToken,
		SessionToken:     a.Credentials.SessionToken,
		ClientID:         a.Credentials.ClientID,
		ChatGPTAccountID: a.Credentials.ChatGPTAccountID,
		AccountType:      normalizeType(a.Name, a.Platform),
		Email:            pickImportEmail(a.Extra.Email, a.Credentials.Email, a.Name),
		Name:             a.Name,
		ProxyKey:         strings.TrimSpace(a.ProxyKey),
	}
	if src.AccessToken == "" || src.Email == "" {
		return src, false
	}
	return src, true
}

func (p subAPIProxy) toImportProxy() (ImportProxy, bool) {
	key := strings.TrimSpace(p.ProxyKey)
	host := strings.TrimSpace(p.Host)
	scheme := strings.ToLower(strings.TrimSpace(p.Protocol))
	if scheme == "" {
		scheme = "http"
	}
	if key == "" || host == "" || p.Port <= 0 {
		return ImportProxy{}, false
	}
	return ImportProxy{
		Key:      key,
		Name:     strings.TrimSpace(p.Name),
		Scheme:   scheme,
		Host:     host,
		Port:     p.Port,
		Username: strings.TrimSpace(p.Username),
		Password: p.Password,
		Enabled:  !strings.EqualFold(strings.TrimSpace(p.Status), "disabled"),
	}, true
}

// tokenFileB 对应 token_xxx.json。
type tokenFileB struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	AccountID    string `json:"account_id"`
	Email        string `json:"email"`
	Type         string `json:"type"`
	ClientID     string `json:"client_id"`
	Expired      string `json:"expired"`
}

func (b tokenFileB) toSource() (ImportSource, bool) {
	src := ImportSource{
		AccessToken:      b.AccessToken,
		RefreshToken:     b.RefreshToken,
		Email:            strings.TrimSpace(b.Email),
		ChatGPTAccountID: b.AccountID,
		ClientID:         b.ClientID,
		AccountType:      strings.ToLower(strings.TrimSpace(b.Type)),
	}
	if src.AccountType == "" {
		src.AccountType = "codex"
	}
	if b.Expired != "" {
		if t, err := time.Parse(time.RFC3339, b.Expired); err == nil {
			src.ExpiredAt = t
		}
	}
	if src.AccessToken == "" || src.Email == "" {
		return src, false
	}
	return src, true
}

// emailFromName 把 sub2api 的 name (codex-user_hotmail.com) 反推成 email。
func emailFromName(name string) string {
	if name == "" {
		return ""
	}
	n := name
	for _, prefix := range []string{"codex-", "chatgpt-", "openai-"} {
		if strings.HasPrefix(n, prefix) {
			n = strings.TrimPrefix(n, prefix)
			break
		}
	}
	// 最后一个 _ 之前视为 localpart,之后视为 domain
	idx := strings.LastIndex(n, "_")
	if idx > 0 && idx < len(n)-1 {
		return n[:idx] + "@" + n[idx+1:]
	}
	return ""
}

func pickImportEmail(extraEmail, credentialsEmail, name string) string {
	for _, candidate := range []string{
		strings.TrimSpace(extraEmail),
		strings.TrimSpace(credentialsEmail),
		strings.TrimSpace(name),
		emailFromName(name),
	} {
		if looksLikeEmail(candidate) {
			return strings.ToLower(candidate)
		}
	}
	return ""
}

func looksLikeEmail(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	at := strings.LastIndex(s, "@")
	dot := strings.LastIndex(s, ".")
	return at > 0 && dot > at+1 && dot < len(s)-1
}

func normalizeType(name, platform string) string {
	lower := strings.ToLower(name + " " + platform)
	switch {
	case strings.Contains(lower, "codex"):
		return "codex"
	case strings.Contains(lower, "chatgpt"):
		return "chatgpt"
	case strings.Contains(lower, "openai"):
		return "codex"
	default:
		return "codex"
	}
}

// ImportBatch 执行批量导入。
// 处理策略:
//   - 同一批内 email 去重(后者覆盖前者)
//   - email 已存在则按 UpdateExisting 决定更新或 skip
//   - 每 BatchSize 条让出一次 CPU,并检查 ctx.Done(),便于大批量
//   - 不做整体事务(失败项不影响成功项);单条失败只影响该条
func (s *Service) ImportBatch(ctx context.Context, items []ImportSource, opt ImportOptions) *ImportSummary {
	if opt.BatchSize <= 0 {
		opt.BatchSize = 200
	}
	if opt.DefaultClientID == "" {
		opt.DefaultClientID = "app_EMoamEEZ73f0CkXaXp7hrann"
	}

	// email 去重(后者覆盖)
	seen := make(map[string]int, len(items))
	dedup := make([]ImportSource, 0, len(items))
	for _, it := range items {
		if it.Email == "" {
			continue
		}
		key := strings.ToLower(it.Email)
		if idx, ok := seen[key]; ok {
			dedup[idx] = it // 覆盖
		} else {
			seen[key] = len(dedup)
			dedup = append(dedup, it)
		}
	}

	sum := &ImportSummary{
		Total:   len(dedup),
		Results: make([]ImportLineResult, 0, len(dedup)),
	}

	for i, it := range dedup {
		if i > 0 && i%opt.BatchSize == 0 {
			// 让出一次 CPU;大批量下防止长时间独占
			select {
			case <-ctx.Done():
				sum.Failed += len(dedup) - i
				sum.Results = append(sum.Results, ImportLineResult{
					Index: i, Email: "", Status: "failed", Reason: "导入被取消",
				})
				return sum
			default:
			}
		}
		res := s.importOne(ctx, i, it, opt)
		switch res.Status {
		case "created":
			sum.Created++
		case "updated":
			sum.Updated++
		case "skipped":
			sum.Skipped++
		case "failed":
			sum.Failed++
		}
		sum.Results = append(sum.Results, res)
	}
	return sum
}

func (s *Service) importOne(ctx context.Context, idx int, it ImportSource, opt ImportOptions) ImportLineResult {
	out := ImportLineResult{Index: idx, Email: it.Email}
	fileProxyID := s.importProxyID(it, opt)

	if it.AccessToken == "" {
		out.Status = "failed"
		out.Reason = "缺少 access_token"
		return out
	}

	// 计算过期时间:优先用 JSON 的 expired,其次解析 JWT
	expAt := it.ExpiredAt
	if expAt.IsZero() {
		expAt = parseJWTExp(it.AccessToken)
	}

	clientID := it.ClientID
	if clientID == "" {
		clientID = opt.DefaultClientID
	}
	accountType := it.AccountType
	if accountType == "" {
		accountType = "codex"
	}

	// 查是否已存在
	existing, err := s.dao.GetByEmail(ctx, it.Email)
	if err != nil {
		out.Status = "failed"
		out.Reason = "查询失败:" + err.Error()
		return out
	}

	atEnc, err := s.cipher.EncryptString(it.AccessToken)
	if err != nil {
		out.Status = "failed"
		out.Reason = "AT 加密失败:" + err.Error()
		return out
	}
	var rtEnc, stEnc string
	if it.RefreshToken != "" {
		if v, err := s.cipher.EncryptString(it.RefreshToken); err == nil {
			rtEnc = v
		}
	}
	if it.SessionToken != "" {
		if v, err := s.cipher.EncryptString(it.SessionToken); err == nil {
			stEnc = v
		}
	}

	if existing == nil {
		// 新建
		a := &Account{
			Email:            it.Email,
			AuthTokenEnc:     atEnc,
			ClientID:         clientID,
			ChatGPTAccountID: it.ChatGPTAccountID,
			AccountType:      accountType,
			PlanType:         "free",
			DailyImageQuota:  100,
			Status:           StatusHealthy,
		}
		if rtEnc != "" {
			a.RefreshTokenEnc.String = rtEnc
			a.RefreshTokenEnc.Valid = true
		}
		if stEnc != "" {
			a.SessionTokenEnc.String = stEnc
			a.SessionTokenEnc.Valid = true
		}
		if !expAt.IsZero() {
			a.TokenExpiresAt.Time = expAt
			a.TokenExpiresAt.Valid = true
		}
		id, err := s.dao.Create(ctx, a)
		if err != nil {
			out.Status = "failed"
			out.Reason = "入库失败:" + err.Error()
			return out
		}
		bindProxyID := fileProxyID
		if bindProxyID == 0 {
			bindProxyID = opt.DefaultProxyID
		}
		if bindProxyID > 0 {
			if err := s.dao.SetBinding(ctx, id, bindProxyID); err != nil {
				out.Reason = "账号已创建,代理绑定失败:" + err.Error()
			}
		}
		out.Status = "created"
		out.ID = id
		return out
	}

	// 已存在
	if !opt.UpdateExisting {
		out.ID = existing.ID
		if fileProxyID > 0 {
			bound, err := s.bindImportedProxyIfUnbound(ctx, existing.ID, fileProxyID)
			if err != nil {
				out.Status = "failed"
				out.Reason = "补绑文件代理失败:" + err.Error()
				return out
			}
			if bound {
				out.Status = "updated"
				out.Reason = "邮箱已存在,已补绑文件代理"
				return out
			}
		}
		out.Status = "skipped"
		out.Reason = "邮箱已存在"
		return out
	}
	// 更新 token 字段,其它字段保持
	existing.AuthTokenEnc = atEnc
	if rtEnc != "" {
		existing.RefreshTokenEnc.String = rtEnc
		existing.RefreshTokenEnc.Valid = true
	}
	if stEnc != "" {
		existing.SessionTokenEnc.String = stEnc
		existing.SessionTokenEnc.Valid = true
	}
	if clientID != "" {
		existing.ClientID = clientID
	}
	if it.ChatGPTAccountID != "" {
		existing.ChatGPTAccountID = it.ChatGPTAccountID
	}
	if accountType != "" {
		existing.AccountType = accountType
	}
	if !expAt.IsZero() {
		existing.TokenExpiresAt.Time = expAt
		existing.TokenExpiresAt.Valid = true
	}
	// 复活已死账号(导入新 token 视为重新投放)
	if existing.Status == StatusDead || existing.Status == StatusSuspicious {
		existing.Status = StatusHealthy
	}
	if err := s.dao.Update(ctx, existing); err != nil {
		out.Status = "failed"
		out.Reason = "更新失败:" + err.Error()
		return out
	}
	out.Status = "updated"
	out.ID = existing.ID
	if fileProxyID > 0 {
		bound, err := s.bindImportedProxyIfUnbound(ctx, existing.ID, fileProxyID)
		if err != nil {
			out.Reason = "账号已更新,补绑文件代理失败:" + err.Error()
			return out
		}
		if bound {
			out.Reason = "账号已更新并补绑文件代理"
		}
	}
	return out
}
