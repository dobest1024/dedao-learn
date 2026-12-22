package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dedao-learn/internal/db"
	"dedao-learn/internal/sysutil"
)

const (
	obsidianSettingsKey = "integration_obsidian_v1"
	ankiSettingsKey     = "integration_anki_v1"
	defaultObsidianDir  = "DedaoSip"
	defaultAnkiURL      = "http://127.0.0.1:8765"
	defaultAnkiDeck     = "细品得到 · 知识复习"
)

// ObsidianConfig Obsidian 仓库直连配置。
type ObsidianConfig struct {
	VaultPath     string `json:"vaultPath"`
	FolderName    string `json:"folderName"`
	IncludeElites bool   `json:"includeElites"`
}

// AnkiConfig AnkiConnect 推送配置。
type AnkiConfig struct {
	URL  string `json:"url"`
	Deck string `json:"deck"`
}

func (s *Server) registerIntegrationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/integrations/obsidian", s.handleGetObsidianConfig)
	mux.HandleFunc("PUT /api/integrations/obsidian", s.handlePutObsidianConfig)
	mux.HandleFunc("POST /api/integrations/obsidian/sync", s.accountHandler(s.handleSyncObsidian, false))

	mux.HandleFunc("GET /api/integrations/anki", s.handleGetAnkiConfig)
	mux.HandleFunc("PUT /api/integrations/anki", s.handlePutAnkiConfig)
	mux.HandleFunc("POST /api/integrations/anki/test", s.handleTestAnki)
	mux.HandleFunc("POST /api/integrations/anki/sync", s.handleSyncAnki)
}

func (s *Server) loadObsidianConfig() ObsidianConfig {
	cfg := ObsidianConfig{FolderName: defaultObsidianDir}
	if raw, err := s.db.GetSetting(obsidianSettingsKey); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if strings.TrimSpace(cfg.FolderName) == "" {
		cfg.FolderName = defaultObsidianDir
	}
	return cfg
}

func sanitizeObsidianFolderName(name string) (string, error) {
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if name == "" {
		return defaultObsidianDir, nil
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\:*?"<>|`) {
		return "", errors.New("子文件夹名不能包含路径分隔符、.. 或非法字符")
	}
	if sysutil.IsWindowsReservedName(name) {
		return "", errors.New("子文件夹名不能使用系统保留名称（如 CON/PRN/AUX/NUL）")
	}
	if len([]rune(name)) > 120 {
		return "", errors.New("子文件夹名过长（最多 120 字符）")
	}
	return name, nil
}

func validateObsidianVaultDir(vaultPath, folderName string) (resolvedVault, targetDir string, err error) {
	vp := strings.TrimSpace(vaultPath)
	if vp == "" {
		return "", "", errors.New("请先填写本机 Obsidian 仓库目录（vaultPath）")
	}
	cleanVault := filepath.Clean(vp)
	if !filepath.IsAbs(cleanVault) {
		return "", "", errors.New("Obsidian 仓库路径必须为本机绝对路径")
	}
	realVault, err := filepath.EvalSymlinks(cleanVault)
	if err != nil {
		return "", "", errors.New("Obsidian 仓库目录不存在或无法访问")
	}
	info, err := os.Stat(realVault)
	if err != nil || !info.IsDir() {
		return "", "", errors.New("Obsidian 仓库路径必须是已存在的目录")
	}
	safeFolder, err := sanitizeObsidianFolderName(folderName)
	if err != nil {
		return "", "", err
	}
	target := filepath.Clean(filepath.Join(realVault, safeFolder))
	rel, err := filepath.Rel(realVault, target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", "", errors.New("目标导出目录越界，已拒绝写入")
	}
	return realVault, target, nil
}

func (s *Server) handleGetObsidianConfig(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.loadObsidianConfig())
}

func (s *Server) handlePutObsidianConfig(w http.ResponseWriter, r *http.Request) {
	var req ObsidianConfig
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 Obsidian 配置参数")
		return
	}
	safeFolder, err := sanitizeObsidianFolderName(req.FolderName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.VaultPath = strings.TrimSpace(req.VaultPath)
	req.FolderName = safeFolder
	if req.VaultPath != "" {
		if _, _, err := validateObsidianVaultDir(req.VaultPath, req.FolderName); err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}
	raw, _ := json.Marshal(req)
	if err := s.db.SetSetting(obsidianSettingsKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存 Obsidian 配置失败")
		return
	}
	writeOK(w, req)
}

func (s *Server) handleSyncObsidian(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadObsidianConfig()
	// 支持请求体临时覆盖（兼容 chunked 传输编码）
	var override struct {
		VaultPath     *string `json:"vaultPath"`
		FolderName    *string `json:"folderName"`
		IncludeElites *bool   `json:"includeElites"`
	}
	if err := decodeJSON(r, &override); err == nil {
		if override.VaultPath != nil {
			cfg.VaultPath = strings.TrimSpace(*override.VaultPath)
		}
		if override.FolderName != nil {
			cfg.FolderName = strings.TrimSpace(*override.FolderName)
		}
		if override.IncludeElites != nil {
			cfg.IncludeElites = *override.IncludeElites
		}
	}

	realVault, targetDir, err := validateObsidianVaultDir(cfg.VaultPath, cfg.FolderName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "创建 Obsidian 同步目录失败："+err.Error())
		return
	}
	// 再次验证创建后的 targetDir 未经 symlink 逃逸出 realVault
	if evalTarget, err := filepath.EvalSymlinks(targetDir); err == nil {
		if rel, err := filepath.Rel(realVault, evalTarget); err != nil || strings.HasPrefix(rel, "..") {
			writeErr(w, http.StatusBadRequest, "bad_request", "目标目录指向仓库外部，已拒绝写入")
			return
		}
		targetDir = evalTarget
	}

	s.obsidianMu.Lock()
	defer s.obsidianMu.Unlock()
	hls, err := s.db.ExportHighlights("")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取划线数据失败")
		return
	}
	actions, err := s.db.ListActionItems("all", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取行动清单失败")
		return
	}

	type productBundle struct {
		enid       string
		title      string
		author     string
		highlights []db.Highlight
		actions    []db.ActionItem
		elites     []db.CachedEliteDoc
	}
	bundles := map[string]*productBundle{}
	getBundle := func(enid, title, author string) *productBundle {
		key := strings.TrimSpace(enid)
		if key == "" {
			key = "_uncategorized"
		}
		b, ok := bundles[key]
		if !ok {
			b = &productBundle{enid: enid, title: strings.TrimSpace(title), author: strings.TrimSpace(author)}
			if enid != "" {
				if p, err := s.db.GetProduct(enid); err == nil {
					if p.Title != "" {
						b.title = p.Title
					}
					if p.Author != "" {
						b.author = p.Author
					}
				}
			}
			if b.title == "" {
				b.title = nz(enid, "未分类课程")
			}
			bundles[key] = b
		}
		return b
	}

	for _, h := range hls {
		b := getBundle(h.ProductEnid, h.ProductTitle, h.Author)
		b.highlights = append(b.highlights, h)
	}
	for _, a := range actions {
		b := getBundle(a.ProductEnid, a.ProductTitle, "")
		b.actions = append(b.actions, a)
	}
	if cfg.IncludeElites {
		allElites, err := s.db.ExportElites()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "读取官方划重点失败")
			return
		}
		for _, e := range allElites {
			if e.ProductEnid != "" {
				b := getBundle(e.ProductEnid, e.ProductTitle, e.Author)
				b.elites = append(b.elites, e)
			}
		}
	}
	keys := make([]string, 0, len(bundles))
	for k := range bundles {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	writtenFiles := 0
	totalHighlights := 0
	existing, err := obsidianFiles(targetDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取 Obsidian 目录失败")
		return
	}
	nowStr := time.Now().Format("2006-01-02 15:04:05")

	for _, k := range keys {
		b := bundles[k]
		if len(b.highlights) == 0 && len(b.actions) == 0 && len(b.elites) == 0 {
			continue
		}
		var md strings.Builder
		md.WriteString("---\n")
		md.WriteString(fmt.Sprintf("title: %q\n", b.title))
		if b.author != "" {
			md.WriteString(fmt.Sprintf("author: %q\n", b.author))
		}
		if b.enid != "" {
			md.WriteString(fmt.Sprintf("enid: %q\n", b.enid))
		}
		md.WriteString(fmt.Sprintf("updated: %q\n", nowStr))
		md.WriteString("source: \"DedaoSip\"\n")
		md.WriteString("tags:\n  - dedao\n  - dedaosip\n")
		md.WriteString("---\n\n")
		header := md.String()
		md.Reset()
		md.WriteString("# " + b.title + "\n\n")
		md.WriteString(fmt.Sprintf("关联索引：[[%s]]", b.title))
		if b.author != "" {
			md.WriteString(fmt.Sprintf(" · [[%s]]", b.author))
		}
		md.WriteString("\n\n")

		if len(b.highlights) > 0 {
			md.WriteString("## 划线与笔记\n\n")
			sort.Slice(b.highlights, func(i, j int) bool {
				if b.highlights[i].LessonEnid != b.highlights[j].LessonEnid {
					return b.highlights[i].LessonEnid < b.highlights[j].LessonEnid
				}
				return b.highlights[i].BlockIndex < b.highlights[j].BlockIndex
			})
			curLesson := "\x00"
			for _, h := range b.highlights {
				if h.LessonEnid != curLesson {
					curLesson = h.LessonEnid
					md.WriteString("### " + nz(h.LessonTitle, h.LessonEnid) + "\n\n")
				}
				for _, line := range strings.Split(strings.TrimSpace(h.Text), "\n") {
					md.WriteString("> " + line + "\n")
				}
				md.WriteString("\n")
				if strings.TrimSpace(h.Note) != "" {
					md.WriteString("- **想法**：" + s.embedNoteImages(strings.TrimSpace(h.Note)) + "\n")
				}
				md.WriteString(fmt.Sprintf("- 记录于 `%s`\n\n", time.Unix(h.CreatedAt, 0).Format("2006-01-02")))
				totalHighlights++
			}
		}

		if len(b.actions) > 0 {
			md.WriteString("## 行动清单\n\n")
			for _, a := range b.actions {
				mark := " "
				if a.Status == "done" {
					mark = "x"
				}
				line := fmt.Sprintf("- [%s] %s", mark, strings.TrimSpace(a.Text))
				if a.DueDate != "" {
					line += "（截止：" + a.DueDate + "）"
				}
				md.WriteString(line + "\n")
			}
			md.WriteString("\n")
		}

		if cfg.IncludeElites && len(b.elites) > 0 {
			md.WriteString("## 官方划重点\n\n")
			for _, e := range b.elites {
				prefix := ""
				if e.LessonTitle != "" {
					prefix = "**" + e.LessonTitle + "**："
				}
				md.WriteString("- " + prefix + strings.TrimSpace(e.Text) + "\n")
			}
			md.WriteString("\n")
		}

		if err := syncObsidianFile(targetDir, existing, k, safeMarkdownName(b.title), header, md.String()); err != nil {
			writeErr(w, http.StatusInternalServerError, "internal", "写入 Obsidian 文件失败："+err.Error())
			return
		}
		writtenFiles++
	}

	writeOK(w, map[string]any{
		"writtenFiles":    writtenFiles,
		"totalHighlights": totalHighlights,
		"targetDir":       targetDir,
	})
}

func safeMarkdownName(s string) string {
	stripped := strings.Map(func(ch rune) rune {
		if ch == '\n' {
			return ' '
		}
		if ch >= 0 && ch <= 0x1F {
			return -1
		}
		return ch
	}, s)
	r := strings.NewReplacer("/", "-", "\\", "-", ":", "：", "*", "_", "?", "", "\"", "", "<", "", ">", "", "|", "-", "..", "")
	out := strings.TrimRight(strings.TrimSpace(r.Replace(stripped)), ". ")
	if runes := []rune(out); len(runes) > 120 {
		out = strings.TrimRight(string(runes[:120]), ". ")
	}
	if out == "" || sysutil.IsWindowsReservedName(out) {
		return "dedao-note"
	}
	return out
}

// ───────────────────────── AnkiConnect 推送（严格 127.0.0.1 / localhost） ─────────────────────────

func (s *Server) loadAnkiConfig() AnkiConfig {
	cfg := AnkiConfig{
		URL:  defaultAnkiURL,
		Deck: defaultAnkiDeck,
	}
	if raw, err := s.db.GetSetting(ankiSettingsKey); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if strings.TrimSpace(cfg.URL) == "" {
		cfg.URL = defaultAnkiURL
	}
	if strings.TrimSpace(cfg.Deck) == "" {
		cfg.Deck = defaultAnkiDeck
	}
	return cfg
}

func validateLoopbackAnkiURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = defaultAnkiURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("AnkiConnect 地址格式无效")
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" {
		return "", errors.New("安全限制：AnkiConnect 仅允许连接本机 127.0.0.1 或 localhost")
	}
	return u.String(), nil
}

func (s *Server) callAnkiConnect(ctx context.Context, endpoint, action string, params map[string]any) (json.RawMessage, error) {
	validURL, err := validateLoopbackAnkiURL(endpoint)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"action":  action,
		"version": 6,
	}
	if params != nil {
		payload["params"] = params
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, validURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接本机 AnkiConnect（%s），请确认 Anki 已打开并安装 AnkiConnect 插件", validURL)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("AnkiConnect 返回异常状态码 %d", resp.StatusCode)
	}
	var rpcResp struct {
		Result json.RawMessage `json:"result"`
		Error  *string         `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return nil, errors.New("解析 AnkiConnect 响应失败")
	}
	if rpcResp.Error != nil && strings.TrimSpace(*rpcResp.Error) != "" {
		return nil, errors.New(*rpcResp.Error)
	}
	return rpcResp.Result, nil
}

func (s *Server) handleGetAnkiConfig(w http.ResponseWriter, r *http.Request) {
	writeOK(w, s.loadAnkiConfig())
}

func (s *Server) handlePutAnkiConfig(w http.ResponseWriter, r *http.Request) {
	var req AnkiConfig
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的 Anki 配置参数")
		return
	}
	validURL, err := validateLoopbackAnkiURL(req.URL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.URL = validURL
	req.Deck = nz(strings.TrimSpace(req.Deck), defaultAnkiDeck)
	raw, _ := json.Marshal(req)
	if err := s.db.SetSetting(ankiSettingsKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "保存 Anki 配置失败")
		return
	}
	writeOK(w, req)
}

func (s *Server) handleTestAnki(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadAnkiConfig()
	var override struct {
		URL  string `json:"url"`
		Deck string `json:"deck"`
	}
	if err := decodeJSON(r, &override); err == nil {
		if strings.TrimSpace(override.URL) != "" {
			cfg.URL = override.URL
		}
		if strings.TrimSpace(override.Deck) != "" {
			cfg.Deck = override.Deck
		}
	}
	if _, err := validateLoopbackAnkiURL(cfg.URL); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	res, err := s.callAnkiConnect(r.Context(), cfg.URL, "version", nil)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}
	var ver int
	_ = json.Unmarshal(res, &ver)
	writeOK(w, map[string]any{
		"ok":      true,
		"version": ver,
		"deck":    cfg.Deck,
	})
}

func (s *Server) handleSyncAnki(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadAnkiConfig()
	var override struct {
		URL  string `json:"url"`
		Deck string `json:"deck"`
	}
	if err := decodeJSON(r, &override); err == nil {
		if strings.TrimSpace(override.URL) != "" {
			cfg.URL = override.URL
		}
		if strings.TrimSpace(override.Deck) != "" {
			cfg.Deck = override.Deck
		}
	}
	if _, err := validateLoopbackAnkiURL(cfg.URL); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	if _, err := s.callAnkiConnect(r.Context(), cfg.URL, "createDeck", map[string]any{
		"deck": cfg.Deck,
	}); err != nil {
		writeErr(w, http.StatusBadGateway, "upstream", err.Error())
		return
	}

	// 汇总划线笔记与费曼/手动复习卡（短读锁内快照，绝不跨越 Anki HTTP 调用持锁）
	var cards []db.ReviewCard
	if err := s.withAccountReadLock(func() error {
		if _, err := s.db.SyncHighlightReviewCards(); err != nil {
			return err
		}
		var lErr error
		cards, lErr = s.db.ListAllReviewCards("", -1)
		return lErr
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取待同步卡片失败")
		return
	}
	if len(cards) == 0 {
		writeOK(w, map[string]any{"added": 0, "skipped": 0, "total": 0})
		return
	}

	notes := make([]map[string]any, 0, len(cards))
	for _, c := range cards {
		front := strings.TrimSpace(c.Front)
		if front == "" {
			continue
		}
		back := strings.TrimSpace(c.Back)
		var meta []string
		if c.ProductTitle != "" {
			meta = append(meta, "《"+c.ProductTitle+"》")
		}
		if c.LessonTitle != "" {
			meta = append(meta, c.LessonTitle)
		}
		if c.Author != "" {
			meta = append(meta, c.Author)
		}
		backHTML := strings.ReplaceAll(html.EscapeString(back), "\n", "<br>")
		if len(meta) > 0 {
			backHTML += "<br><br><small style=\"color:#666\">" + html.EscapeString(strings.Join(meta, " · ")) + "</small>"
		}
		tags := []string{"dedaosip", "source:" + nz(c.SourceType, "highlight")}
		notes = append(notes, map[string]any{
			"deckName":  cfg.Deck,
			"modelName": "Basic",
			"fields": map[string]string{
				"Front": strings.ReplaceAll(html.EscapeString(front), "\n", "<br>"),
				"Back":  backHTML,
			},
			"options": map[string]any{
				"allowDuplicate": false,
				"duplicateScope": "deck",
			},
			"tags": tags,
		})
	}

	added, skipped := 0, 0
	for start := 0; start < len(notes); start += 100 {
		batch := notes[start:min(start+100, len(notes))]
		raw, err := s.callAnkiConnect(r.Context(), cfg.URL, "addNotes", map[string]any{"notes": batch})
		if err != nil {
			writeErr(w, http.StatusBadGateway, "upstream", fmt.Sprintf("已新增 %d，跳过 %d，推送中断：%v", added, skipped, err))
			return
		}
		var ids []*int64
		if json.Unmarshal(raw, &ids) != nil || len(ids) != len(batch) {
			writeErr(w, 502, "upstream", "Anki 返回的卡片数量不符")
			return
		}
		for _, id := range ids {
			if id != nil && *id > 0 {
				added++
			} else {
				skipped++
			}
		}
	}
	writeOK(w, map[string]any{
		"added":   added,
		"skipped": skipped,
		"total":   len(notes),
	})
}
