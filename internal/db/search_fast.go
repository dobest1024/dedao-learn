package db

import (
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

// 新增文档类型（ebook_chapter / ai_thread / mental_model）在 FTS5 search_index 中的 rowid 映射，
// 避免 UNINDEXED 列 DELETE 引发的全表扫描：914 本电子书 × 数十章回填时仍保持毫秒级写入。

type queryExecer interface {
	Exec(string, ...any) (sql.Result, error)
	QueryRow(string, ...any) *sql.Row
}

// indexDocFast 用 rowid 映射表幂等写入 search_index（仅用于映射表诞生后才出现的新文档类型）。
func indexDocFast(x queryExecer, docType, docID, productEnid, title, body string) error {
	if err := unindexDocFast(x, docType, docID); err != nil {
		return err
	}
	if strings.TrimSpace(title) == "" && strings.TrimSpace(body) == "" {
		return nil
	}
	res, err := x.Exec(`INSERT INTO search_index(doc_type,doc_id,product_enid,title,body) VALUES(?,?,?,?,?)`, docType, docID, productEnid, title, body)
	if err != nil {
		return err
	}
	rowID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	_, err = x.Exec(`INSERT INTO search_doc_rowids(doc_type,doc_id,row_id) VALUES(?,?,?)
ON CONFLICT(doc_type,doc_id) DO UPDATE SET row_id=excluded.row_id`, docType, docID, rowID)
	return err
}

// unindexDocFast 按 rowid 映射删除 search_index 中的文档。
func unindexDocFast(x queryExecer, docType, docID string) error {
	var rowID int64
	err := x.QueryRow(`SELECT row_id FROM search_doc_rowids WHERE doc_type=? AND doc_id=?`, docType, docID).Scan(&rowID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := x.Exec(`DELETE FROM search_index WHERE rowid=?`, rowID); err != nil {
		return err
	}
	_, err = x.Exec(`DELETE FROM search_doc_rowids WHERE doc_type=? AND doc_id=?`, docType, docID)
	return err
}

// SearchIndexHit FTS5 全文候选召回条目（供 brain 两阶段检索使用）。
type SearchIndexHit struct {
	DocType     string
	DocID       string
	ProductEnid string
	Title       string
	Body        string
}

// SearchIndexCandidates 用 FTS5 trigram 对一组词项做 OR 召回（按 bm25 rank 排序，上限 limit）。
// 3 字及以上词项走 MATCH；若全部词项不足 3 字，则退化为 LIKE 子串召回。
func (d *DB) SearchIndexCandidates(terms []string, docTypes []string, limit int, products ...string) ([]SearchIndexHit, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var long, short []string
	seen := map[string]bool{}
	for _, t := range terms {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		if utf8.RuneCountInString(t) >= 3 {
			long = append(long, t)
		} else if utf8.RuneCountInString(t) == 2 {
			short = append(short, t)
		}
	}
	if len(long) > 48 {
		long = long[:48]
	}
	if len(short) > 6 {
		short = short[:6]
	}
	typeCond := ""
	var typeArgs []any
	if len(docTypes) > 0 {
		ph := make([]string, 0, len(docTypes))
		for _, dt := range docTypes {
			ph = append(ph, "?")
			typeArgs = append(typeArgs, dt)
		}
		typeCond = " AND doc_type IN (" + strings.Join(ph, ",") + ")"
	}
	if len(products) > 0 {
		typeCond += " AND product_enid IN (?" + strings.Repeat(",?", len(products)-1) + ")"
		for _, id := range products {
			typeArgs = append(typeArgs, id)
		}
	}
	// 防止其他账号的划线/对话/模型占满 FTS5 候选窗口。
	typeCond += ` AND (
		doc_type NOT IN ('highlight','ai_thread','mental_model')
		OR (doc_type='highlight' AND EXISTS (SELECT 1 FROM current_highlights ch WHERE ch.id = search_index.doc_id))
		OR (doc_type='ai_thread' AND EXISTS (SELECT 1 FROM current_ai_threads ct WHERE ct.id = search_index.doc_id))
		OR (doc_type='mental_model' AND EXISTS (SELECT 1 FROM current_mental_models cm WHERE cm.id = search_index.doc_id))
	)`
	var rows *sql.Rows
	var err error
	if len(long) > 0 {
		parts := make([]string, 0, len(long))
		for _, t := range long {
			parts = append(parts, `"`+strings.ReplaceAll(t, `"`, `""`)+`"`)
		}
		args := append([]any{strings.Join(parts, " OR ")}, typeArgs...)
		args = append(args, limit)
		rows, err = d.sql.Query(`SELECT doc_type, doc_id, product_enid, title, body FROM search_index WHERE search_index MATCH ?`+typeCond+` ORDER BY rank LIMIT ?`, args...)
	} else if len(short) > 0 {
		var conds []string
		var args []any
		for _, t := range short {
			pat := "%" + escapeLike(t) + "%"
			conds = append(conds, `(title LIKE ? ESCAPE '\' OR body LIKE ? ESCAPE '\')`)
			args = append(args, pat, pat)
		}
		args = append(args, typeArgs...)
		args = append(args, limit)
		rows, err = d.sql.Query(`SELECT doc_type, doc_id, product_enid, title, body FROM search_index WHERE (`+strings.Join(conds, " OR ")+`)`+typeCond+` LIMIT ?`, args...)
	} else {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchIndexHit
	for rows.Next() {
		var h SearchIndexHit
		if err := rows.Scan(&h.DocType, &h.DocID, &h.ProductEnid, &h.Title, &h.Body); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
