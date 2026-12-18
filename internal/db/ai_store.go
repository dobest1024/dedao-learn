package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"strings"
)

const providerKeyPrefix = "ai_provider_key_v1:"

// AICardDeckRecord SQLite ai_cards 表记录。
type AICardDeckRecord struct {
	TargetKey   string
	TargetKind  string
	TargetID    string
	Title       string
	SourceTitle string
	Author      string
	ModelLabel  string
	IsFallback  bool
	SlidesJSON  string
	UpdatedAt   int64
}

// GetAICardDeck 按 target_key 读取已落盘的知识卡片组。
func (d *DB) GetAICardDeck(targetKey string) (AICardDeckRecord, bool, error) {
	var rec AICardDeckRecord
	var fb int
	err := d.sql.QueryRow(
		`SELECT target_key,target_kind,target_id,title,source_title,author,model_label,is_fallback,slides_json,updated_at FROM ai_cards WHERE target_key=?`,
		targetKey,
	).Scan(
		&rec.TargetKey,
		&rec.TargetKind,
		&rec.TargetID,
		&rec.Title,
		&rec.SourceTitle,
		&rec.Author,
		&rec.ModelLabel,
		&fb,
		&rec.SlidesJSON,
		&rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AICardDeckRecord{}, false, nil
	}
	if err != nil {
		return AICardDeckRecord{}, false, err
	}
	rec.IsFallback = fb != 0
	return rec, true, nil
}

// PutAICardDeck 插入或覆盖更新知识卡片组缓存。
func (d *DB) PutAICardDeck(rec AICardDeckRecord) error {
	if rec.UpdatedAt <= 0 {
		rec.UpdatedAt = d.now().Unix()
	}
	_, err := d.sql.Exec(
		`INSERT INTO ai_cards(target_key,target_kind,target_id,title,source_title,author,model_label,is_fallback,slides_json,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(target_key) DO UPDATE SET
  target_kind=excluded.target_kind,
  target_id=excluded.target_id,
  title=excluded.title,
  source_title=excluded.source_title,
  author=excluded.author,
  model_label=excluded.model_label,
  is_fallback=excluded.is_fallback,
  slides_json=excluded.slides_json,
  updated_at=excluded.updated_at`,
		rec.TargetKey,
		rec.TargetKind,
		rec.TargetID,
		rec.Title,
		rec.SourceTitle,
		rec.Author,
		rec.ModelLabel,
		b2i(rec.IsFallback),
		rec.SlidesJSON,
		rec.UpdatedAt,
	)
	return err
}

// GetProviderAPIKey 读取独立存储的单个 Provider APIKey（不存在返回 ""）。
func (d *DB) GetProviderAPIKey(providerID string) (string, error) {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return "", nil
	}
	return d.GetSetting(providerKeyPrefix + providerID)
}

// SetProviderAPIKey 写入或清空单个 Provider APIKey。
func (d *DB) SetProviderAPIKey(providerID, apiKey string) error {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return nil
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		_, err := d.sql.Exec(`DELETE FROM settings WHERE key=?`, providerKeyPrefix+providerID)
		return err
	}
	return d.SetSetting(providerKeyPrefix+providerID, apiKey)
}

var (
	reSVGTextElem = regexp.MustCompile(`(?is)<text\b[^>]*>(.*?)</text>`)
	reXMLTags     = regexp.MustCompile(`(?is)<[^>]+>`)
)

// ExtractCachedEbookChapterText 从本地已缓存的 ebook_chunks SVG 中按页序提取纯文本（供前端未传 contextText 时兜底）。
func (d *DB) ExtractCachedEbookChapterText(enid, chapterID string) string {
	enid = strings.TrimSpace(enid)
	chapterID = strings.TrimSpace(chapterID)
	if enid == "" || chapterID == "" {
		return ""
	}
	// 优先读取已入脑的章节纯文本（多版式合并后的最完整版本）
	if t, err := d.GetEbookChapterText(enid, chapterID); err == nil && strings.TrimSpace(t.PlainText) != "" {
		return t.PlainText
	}
	// 取最新缓存的一种 layout 下该章的全部已加载分片
	var latestLayout string
	err := d.sql.QueryRow(
		`SELECT layout FROM ebook_chunks WHERE enid=? AND chapter_id=? ORDER BY created_at DESC LIMIT 1`,
		enid, chapterID,
	).Scan(&latestLayout)
	if err != nil || latestLayout == "" {
		return ""
	}
	rows, err := d.sql.Query(
		`SELECT data FROM ebook_chunks WHERE enid=? AND chapter_id=? AND layout=? ORDER BY idx ASC`,
		enid, chapterID, latestLayout,
	)
	if err != nil {
		return ""
	}
	defer rows.Close()

	var out strings.Builder
	for rows.Next() {
		var raw string
		if rows.Scan(&raw) != nil || raw == "" {
			continue
		}
		var chunk struct {
			Pages []struct {
				SVG string `json:"svg"`
			} `json:"pages"`
		}
		if json.Unmarshal([]byte(raw), &chunk) != nil {
			continue
		}
		for _, p := range chunk.Pages {
			matches := reSVGTextElem.FindAllStringSubmatch(p.SVG, -1)
			for _, m := range matches {
				if len(m) < 2 {
					continue
				}
				txt := html.UnescapeString(reXMLTags.ReplaceAllString(m[1], ""))
				txt = strings.TrimSpace(txt)
				if txt != "" {
					out.WriteString(txt)
				}
			}
			out.WriteByte('\n')
		}
	}
	return strings.TrimSpace(out.String())
}
