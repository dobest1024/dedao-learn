package db

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"math"
	"strings"
)

// ───── 可选混合语义向量检索：doc_embeddings 持久化 ─────

// EmbeddingTextMaxRunes 单文档参与向量化的最大字符数（兼顾 8K token 级 Embedding 模型上限）。
const EmbeddingTextMaxRunes = 1500

// EmbeddingSource 待向量化的文档。
type EmbeddingSource struct {
	DocKey      string
	DocType     string // "article" | "ebook_chapter" | "highlight" | "mental_model"
	ProductEnid string
	Text        string
	TextHash    string
}

// EmbeddingVec 已加载的文档向量。
type EmbeddingVec struct {
	DocKey      string
	DocType     string
	ProductEnid string
	Vec         []float32
}

// EmbeddingDocKey 统一的向量文档键。
func EmbeddingDocKey(docType, id string) string { return docType + ":" + id }

// HashEmbeddingText 文本指纹。
func HashEmbeddingText(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

func clipRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// EncodeVec float32 小端序编码。
func EncodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(f))
	}
	return b
}

// DecodeVec float32 小端序解码。
func DecodeVec(b []byte) []float32 {
	n := len(b) / 4
	v := make([]float32, n)
	for i := 0; i < n; i++ {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return v
}

// forEachEmbeddingSource 依次遍历文稿 / 电子书章节 / 划线 / 思维模型四类可向量化文档。
func (d *DB) forEachEmbeddingSource(fn func(EmbeddingSource) bool) error {
	type q struct {
		docType string
		sql     string
	}
	queries := []q{
		{"mental_model", `SELECT id, source_product_enid, name || char(10) || category || char(10) || summary || char(10) || boundaries || char(10) || pitfalls || char(10) || my_cases FROM current_mental_models`},
		{"highlight", `SELECT id, product_enid, lesson_title || char(10) || text || char(10) || note FROM current_highlights`},
		{"article", `SELECT kind || ':' || enid, product_enid, title || char(10) || substr(CASE WHEN TRIM(plain_text)<>'' THEN plain_text ELSE summary END, 1, 1600) FROM articles WHERE TRIM(plain_text)<>'' OR TRIM(summary)<>''`},
		{"ebook_chapter", `SELECT enid || ':' || chapter_id, enid, chapter_title || char(10) || substr(plain_text, 1, 1600) FROM ebook_chapter_texts WHERE TRIM(plain_text)<>''`},
	}
	for _, qq := range queries {
		rows, err := d.sql.Query(qq.sql)
		if err != nil {
			return err
		}
		var batch []EmbeddingSource
		for rows.Next() {
			var id, prod, text string
			if err := rows.Scan(&id, &prod, &text); err != nil {
				rows.Close()
				return err
			}
			text = clipRunes(text, EmbeddingTextMaxRunes)
			if strings.TrimSpace(text) == "" {
				continue
			}
			batch = append(batch, EmbeddingSource{DocKey: EmbeddingDocKey(qq.docType, id), DocType: qq.docType, ProductEnid: prod, Text: text, TextHash: HashEmbeddingText(text)})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, s := range batch {
			if !fn(s) {
				return nil
			}
		}
	}
	return nil
}

// ListPendingEmbeddingSources 返回最多 limit 条尚未嵌入、模型不一致或 text_hash 变更的文档，以及可向量化文档总数。
func (d *DB) ListPendingEmbeddingSources(model string, limit int) ([]EmbeddingSource, int, error) {
	if limit <= 0 {
		limit = 64
	}
	existing := map[string]string{}
	rows, err := d.sql.Query(`SELECT doc_key, text_hash FROM doc_embeddings WHERE model=? AND (owner='' OR owner=(SELECT scope FROM learning_account))`, model)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var k, h string
		if rows.Scan(&k, &h) == nil {
			existing[k] = h
		}
	}
	rows.Close()
	total := 0
	var pending []EmbeddingSource
	err = d.forEachEmbeddingSource(func(s EmbeddingSource) bool {
		total++
		if existing[s.DocKey] != s.TextHash && len(pending) < limit {
			pending = append(pending, s)
		}
		return true
	})
	return pending, total, err
}

// PutEmbedding 写入文档向量（共享文档 owner=''，个人文档归属当前账号）。
func (d *DB) PutEmbedding(src EmbeddingSource, model string, vec []float32) error {
	var err error
	if src.DocType == "highlight" || src.DocType == "mental_model" {
		_, err = d.sql.Exec(`INSERT INTO doc_embeddings(owner,doc_key,doc_type,product_enid,model,dim,vec,text_hash,updated_at) VALUES((SELECT scope FROM learning_account),?,?,?,?,?,?,?,?)
ON CONFLICT(owner,doc_key) DO UPDATE SET doc_type=excluded.doc_type, product_enid=excluded.product_enid, model=excluded.model, dim=excluded.dim,
 vec=excluded.vec, text_hash=excluded.text_hash, updated_at=excluded.updated_at`,
			src.DocKey, src.DocType, src.ProductEnid, model, len(vec), EncodeVec(vec), src.TextHash, d.now().Unix())
	} else {
		_, err = d.sql.Exec(`INSERT INTO doc_embeddings(owner,doc_key,doc_type,product_enid,model,dim,vec,text_hash,updated_at) VALUES('',?,?,?,?,?,?,?,?)
ON CONFLICT(owner,doc_key) DO UPDATE SET doc_type=excluded.doc_type, product_enid=excluded.product_enid, model=excluded.model, dim=excluded.dim,
 vec=excluded.vec, text_hash=excluded.text_hash, updated_at=excluded.updated_at`,
			src.DocKey, src.DocType, src.ProductEnid, model, len(vec), EncodeVec(vec), src.TextHash, d.now().Unix())
	}
	return err
}

// EmbeddingStats 指定模型的向量数量与最新写入时间（用于内存缓存失效判断）。
func (d *DB) EmbeddingStats(model string) (count int, maxUpdated int64) {
	_ = d.sql.QueryRow(`SELECT COUNT(1), COALESCE(MAX(updated_at),0) FROM doc_embeddings WHERE model=? AND (owner='' OR owner=(SELECT scope FROM learning_account))`, model).Scan(&count, &maxUpdated)
	return
}

// LoadEmbeddings 加载指定模型的全部向量（仅共享文档与当前账号个人文档）。
func (d *DB) LoadEmbeddings(model string) ([]EmbeddingVec, error) {
	rows, err := d.sql.Query(`SELECT doc_key, doc_type, product_enid, vec FROM doc_embeddings WHERE model=? AND (owner='' OR owner=(SELECT scope FROM learning_account))`, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmbeddingVec
	for rows.Next() {
		var e EmbeddingVec
		var blob []byte
		if err := rows.Scan(&e.DocKey, &e.DocType, &e.ProductEnid, &blob); err != nil {
			return nil, err
		}
		e.Vec = DecodeVec(blob)
		if len(e.Vec) > 0 {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

// ClearEmbeddings 删除当前账号可见的全部（model 为空）或指定模型的向量。
func (d *DB) ClearEmbeddings(model string) error {
	if strings.TrimSpace(model) == "" {
		_, err := d.sql.Exec(`DELETE FROM doc_embeddings WHERE owner='' OR owner=(SELECT scope FROM learning_account)`)
		return err
	}
	_, err := d.sql.Exec(`DELETE FROM doc_embeddings WHERE model=? AND (owner='' OR owner=(SELECT scope FROM learning_account))`, model)
	return err
}
