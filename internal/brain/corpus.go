package brain

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"dedao-learn/internal/db"
)

// ───── 两阶段检索：FTS5 search_index 候选召回（Top 200）+ 近期活跃文档补充（Top 200）─────
// 解除旧版「最近 500~600 篇」硬截断：10,000+ 讲稿与 914 本电子书仍可毫秒级召回。

const (
	ftsCandidateLimit = 200
	recentDocLimit    = 200
)

type corpusOptions struct {
	query           string
	includeProducts bool
	includeExtras   bool // 思维模型 + 历史 AI 对话（SearchLibrary / ⌘K 专用）
	productFilter   map[string]bool
}

type corpusBuilder struct {
	d         *db.DB
	opts      corpusOptions
	docs      []corpusDoc
	seen      map[string]bool
	prodCache map[string]db.Product
	qTerms    []string
}

func (b *corpusBuilder) allowProduct(enid string) bool {
	return len(b.opts.productFilter) == 0 || b.opts.productFilter[enid]
}

func (b *corpusBuilder) add(doc corpusDoc) {
	if doc.id == "" || b.seen[doc.id] {
		return
	}
	if !b.allowProduct(doc.productEnid) {
		return
	}
	b.seen[doc.id] = true
	b.docs = append(b.docs, doc)
}

func (b *corpusBuilder) product(enid string) db.Product {
	if enid == "" {
		return db.Product{}
	}
	if p, ok := b.prodCache[enid]; ok {
		return p
	}
	p, _ := b.d.GetProduct(enid)
	b.prodCache[enid] = p
	return p
}

// focusText 截取长文中与查询词最相关的若干窗口（长电子书章节命中位置可能远离开头）。
func focusText(body string, terms []string, maxRunes int) string {
	runes := []rune(body)
	if len(runes) <= maxRunes {
		return body
	}
	if len(terms) == 0 {
		return string(runes[:maxRunes])
	}
	lower := strings.ToLower(body)
	const window = 900
	type span struct{ start, end int }
	var spans []span
	for _, t := range terms {
		if utf8.RuneCountInString(t) < 2 {
			continue
		}
		idx := strings.Index(lower, strings.ToLower(t))
		if idx < 0 {
			continue
		}
		pos := utf8.RuneCountInString(lower[:idx])
		s := pos - window/3
		if s < 0 {
			s = 0
		}
		e := s + window
		if e > len(runes) {
			e = len(runes)
		}
		overlap := false
		for _, sp := range spans {
			if s < sp.end && e > sp.start {
				overlap = true
				break
			}
		}
		if !overlap {
			spans = append(spans, span{s, e})
		}
		if len(spans)*window >= maxRunes {
			break
		}
	}
	if len(spans) == 0 {
		return string(runes[:maxRunes])
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	parts := make([]string, 0, len(spans))
	for _, sp := range spans {
		parts = append(parts, string(runes[sp.start:sp.end]))
	}
	return strings.Join(parts, " … ")
}

// pickRecallTerms 选取用于 FTS5 召回的词项：按词频降序，优先 trigram/英文词。
func pickRecallTerms(query string) []string {
	terms := ExtractTerms(query)
	freq := map[string]int{}
	order := map[string]int{}
	for i, t := range terms {
		if _, ok := order[t]; !ok {
			order[t] = i
		}
		freq[t]++
	}
	uniq := make([]string, 0, len(freq))
	for t := range freq {
		uniq = append(uniq, t)
	}
	sort.Slice(uniq, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(uniq[i]) >= 3, utf8.RuneCountInString(uniq[j]) >= 3
		if li != lj {
			return li
		}
		if freq[uniq[i]] != freq[uniq[j]] {
			return freq[uniq[i]] > freq[uniq[j]]
		}
		return order[uniq[i]] < order[uniq[j]]
	})
	if len(uniq) > 60 {
		uniq = uniq[:60]
	}
	return uniq
}

func articleDoc(kind, enid, productEnid, productTitle, lessonTitle, author, summary, body string, updatedAt int64, qTerms []string) corpusDoc {
	body = strings.TrimSpace(body)
	if body == "" {
		body = strings.TrimSpace(summary)
	}
	return corpusDoc{
		id:           kind + ":" + enid,
		embKey:       db.EmbeddingDocKey("article", kind+":"+enid),
		kind:         "article",
		productEnid:  productEnid,
		productTitle: productTitle,
		lessonKind:   kind,
		lessonEnid:   enid,
		lessonTitle:  lessonTitle,
		author:       author,
		quote:        trimRunes(body, 220),
		titleText:    productTitle + " " + lessonTitle,
		searchText:   lessonTitle + " " + productTitle + " " + author + " " + summary + " " + focusText(body, qTerms, 3600),
		createdAt:    updatedAt,
		boost:        1.0,
	}
}

func ebookChapterDoc(enid, chapterID, bookTitle, chapterTitle, author, body string, updatedAt int64, qTerms []string) corpusDoc {
	focused := focusText(body, qTerms, 3600)
	return corpusDoc{
		id:           "ebook:" + enid + ":" + chapterID,
		embKey:       db.EmbeddingDocKey("ebook_chapter", enid+":"+chapterID),
		kind:         "ebook",
		productEnid:  enid,
		productTitle: bookTitle,
		lessonKind:   "ebook",
		lessonEnid:   chapterID,
		lessonTitle:  chapterTitle,
		author:       author,
		quote:        trimRunes(focused, 220),
		titleText:    bookTitle + " " + chapterTitle,
		searchText:   chapterTitle + " " + bookTitle + " " + author + " " + focused,
		createdAt:    updatedAt,
		boost:        1.0,
	}
}

func highlightDoc(h db.Highlight) corpusDoc {
	return corpusDoc{
		id:           h.ID,
		embKey:       db.EmbeddingDocKey("highlight", h.ID),
		kind:         "highlight",
		productEnid:  h.ProductEnid,
		productTitle: h.ProductTitle,
		lessonKind:   h.LessonKind,
		lessonEnid:   h.LessonEnid,
		lessonTitle:  h.LessonTitle,
		author:       h.Author,
		blockIndex:   h.BlockIndex,
		quote:        strings.TrimSpace(h.Text),
		note:         strings.TrimSpace(h.Note),
		titleText:    h.ProductTitle + " " + h.LessonTitle,
		searchText:   h.Text + " " + h.Note + " " + h.LessonTitle + " " + h.ProductTitle + " " + h.Author,
		createdAt:    h.CreatedAt,
		boost:        1.15, // 个人划线与笔记略微加权
	}
}

func mentalModelDoc(m db.MentalModel) corpusDoc {
	return corpusDoc{
		id:           "mental_model:" + m.ID,
		embKey:       db.EmbeddingDocKey("mental_model", m.ID),
		kind:         "mental_model",
		productEnid:  m.SourceProductEnid,
		productTitle: m.SourceProductTitle,
		lessonKind:   m.SourceLessonKind,
		lessonEnid:   m.SourceLessonEnid,
		lessonTitle:  m.Name,
		author:       m.Author,
		quote:        trimRunes(m.Summary, 200),
		note:         trimRunes(m.MyCases, 120),
		titleText:    m.Name + " " + m.Category,
		searchText:   db.MentalModelSearchText(m),
		createdAt:    m.UpdatedAt,
		boost:        1.1,
	}
}

func (b *corpusBuilder) addFTSHit(h db.SearchIndexHit) {
	switch h.DocType {
	case "article":
		kind, enid := splitKindEnid(h.DocID)
		if b.seen[kind+":"+enid] || !b.allowProduct(h.ProductEnid) {
			return
		}
		p := b.product(h.ProductEnid)
		b.add(articleDoc(kind, enid, h.ProductEnid, p.Title, h.Title, p.Author, "", h.Body, p.LastStudiedAt, b.qTerms))
	case "ebook_chapter":
		enid, chapterID := splitKindEnid(h.DocID)
		if b.seen["ebook:"+enid+":"+chapterID] || !b.allowProduct(enid) {
			return
		}
		p := b.product(enid)
		chTitle := h.Title
		if p.Title != "" && strings.HasPrefix(chTitle, p.Title) {
			chTitle = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(chTitle, p.Title), " · "))
		}
		b.add(ebookChapterDoc(enid, chapterID, p.Title, chTitle, p.Author, h.Body, p.LastStudiedAt, b.qTerms))
	case "highlight":
		if b.seen[h.DocID] {
			return
		}
		if hl, err := b.d.GetHighlight(h.DocID); err == nil {
			b.add(highlightDoc(hl))
		}
	case "mental_model":
		if !b.opts.includeExtras || b.seen["mental_model:"+h.DocID] {
			return
		}
		if m, err := b.d.GetMentalModel(h.DocID); err == nil {
			b.add(mentalModelDoc(m))
		}
	case "ai_thread":
		if !b.opts.includeExtras || len(b.opts.productFilter) > 0 {
			return
		}
		b.add(corpusDoc{
			id:          "ai_thread:" + h.DocID,
			kind:        "ai_thread",
			lessonEnid:  h.DocID,
			lessonTitle: h.Title,
			quote:       trimRunes(h.Body, 200),
			titleText:   h.Title,
			searchText:  h.Title + " " + focusText(h.Body, b.qTerms, 3000),
			boost:       0.9,
		})
	case "product":
		if !b.opts.includeProducts {
			return
		}
		if p, err := b.d.GetProduct(h.DocID); err == nil {
			b.addProduct(p)
		}
	}
}

func (b *corpusBuilder) addProduct(p db.Product) {
	b.add(corpusDoc{
		id:           p.Enid,
		kind:         "product",
		productEnid:  p.Enid,
		productTitle: p.Title,
		lessonKind:   p.Kind,
		author:       p.Author,
		quote:        trimRunes(strings.TrimSpace(p.Intro), 180),
		titleText:    p.Title + " " + p.Author,
		searchText:   p.Title + " " + p.Author + " " + p.Intro,
		createdAt:    p.LastStudiedAt,
		boost:        0.95,
	})
}

func splitKindEnid(s string) (string, string) {
	if i := strings.IndexByte(s, ':'); i > 0 {
		return s[:i], s[i+1:]
	}
	return "course", s
}

// loadCorpus 构建两阶段检索语料：
//  1. FTS5 trigram 候选召回 Top 200（文稿 / 电子书章节 / 划线 / [思维模型 / AI 对话 / 课程]）；
//  2. 近期活跃文档补充 Top 200（最近更新的文稿、近期入脑的电子书章节）+ 全部个人划线（≤1000）、官方划重点、电子书书摘。
func loadCorpus(d *db.DB, opts corpusOptions) []corpusDoc {
	b := &corpusBuilder{d: d, opts: opts, seen: map[string]bool{}, prodCache: map[string]db.Product{}}
	var products []string
	for id := range opts.productFilter {
		products = append(products, id)
	}
	if strings.TrimSpace(opts.query) != "" {
		b.qTerms = pickRecallTerms(opts.query)
		docTypes := []string{"article", "ebook_chapter", "highlight"}
		if opts.includeExtras {
			docTypes = append(docTypes, "mental_model", "ai_thread")
		}
		if opts.includeProducts {
			docTypes = append(docTypes, "product")
		}
		if hits, err := d.SearchIndexCandidates(b.qTerms, docTypes, ftsCandidateLimit, products...); err == nil {
			for _, h := range hits {
				b.addFTSHit(h)
			}
		}
	}

	if hls, _, err := d.ListHighlights(db.HighlightFilter{Limit: 1000}); err == nil {
		for _, h := range hls {
			b.add(highlightDoc(h))
		}
	}
	if arts, err := d.ListCachedArticleDocs(recentDocLimit, products...); err == nil {
		for _, a := range arts {
			body := strings.TrimSpace(a.PlainText)
			if body == "" && strings.TrimSpace(a.Summary) == "" {
				continue
			}
			b.add(articleDoc(a.Kind, a.Enid, a.ProductEnid, a.ProductTitle, a.LessonTitle, a.Author, a.Summary, body, a.UpdatedAt, b.qTerms))
		}
	}
	if chs, err := d.ListEbookChapterTexts("", 60); err == nil {
		for _, c := range chs {
			if strings.TrimSpace(c.PlainText) == "" {
				continue
			}
			b.add(ebookChapterDoc(c.Enid, c.ChapterID, c.BookTitle, c.ChapterTitle, c.Author, c.PlainText, c.UpdatedAt, b.qTerms))
		}
	}
	if elites, err := d.ListAllElites(500); err == nil {
		for _, e := range elites {
			b.add(corpusDoc{
				id:           fmt.Sprintf("elite:%s:%s:%d", e.Kind, e.Enid, e.Idx),
				kind:         "elite",
				productEnid:  e.ProductEnid,
				productTitle: e.ProductTitle,
				lessonKind:   e.Kind,
				lessonEnid:   e.Enid,
				lessonTitle:  e.LessonTitle,
				author:       e.Author,
				quote:        strings.TrimSpace(e.Text),
				titleText:    e.ProductTitle + " " + e.LessonTitle,
				searchText:   e.Text + " " + e.LessonTitle + " " + e.ProductTitle + " " + e.Author,
				boost:        1.08,
			})
		}
	}
	if notes, err := d.ListCachedEbookNotes(getActiveUID(d), 800); err == nil {
		for i, n := range notes {
			b.add(corpusDoc{
				id:           fmt.Sprintf("ebook_note:%s:%d", n.Enid, i),
				kind:         "ebook_note",
				productEnid:  n.Enid,
				productTitle: n.BookTitle,
				lessonKind:   "ebook",
				lessonTitle:  n.ChapterTitle,
				author:       n.Author,
				quote:        strings.TrimSpace(n.Text),
				note:         strings.TrimSpace(n.Note),
				titleText:    n.BookTitle + " " + n.ChapterTitle,
				searchText:   n.Text + " " + n.Note + " " + n.ChapterTitle + " " + n.BookTitle + " " + n.Author,
				createdAt:    n.CreateTime,
				boost:        1.12,
			})
		}
	}
	if opts.includeExtras {
		if models, err := d.ListMentalModels("", ""); err == nil {
			for _, m := range models {
				b.add(mentalModelDoc(m))
			}
		}
	}
	if opts.includeProducts {
		if prods, err := d.ListProducts(""); err == nil {
			for _, p := range prods {
				b.addProduct(p)
			}
		}
	}
	return b.docs
}

// ───── 可选混合语义向量检索（Embedding 余弦 + 词法排序 RRF 融合）─────

// Embedder 由 server 注入的查询向量化器（未启用或失败时返回 error，检索平滑回退 FTS5 + TF-IDF）。
type Embedder interface {
	EmbedQuery(ctx context.Context, text string) (vec []float32, model string, err error)
}

var (
	embedderMu sync.RWMutex
	embedders  = map[*db.DB]Embedder{}

	activeUIDMu sync.RWMutex
	activeUIDs  = map[*db.DB]func() string{}

	vecCacheMu sync.Mutex
	vecCaches  = map[*db.DB]*vecCache{}
)

// RegisterActiveUIDProvider 为某个数据库实例注册当前账号 UID 读取器（nil 表示注销；未注册或返回空字符串时不可见账号云端书摘）。
func RegisterActiveUIDProvider(d *db.DB, fn func() string) {
	activeUIDMu.Lock()
	defer activeUIDMu.Unlock()
	if fn == nil {
		delete(activeUIDs, d)
	} else {
		activeUIDs[d] = fn
	}
}

func getActiveUID(d *db.DB) string {
	activeUIDMu.RLock()
	fn := activeUIDs[d]
	activeUIDMu.RUnlock()
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn())
}

type vecCache struct {
	model      string
	count      int
	maxUpdated int64
	vecs       []db.EmbeddingVec
}

// RegisterEmbedder 为某个数据库实例注册查询向量化器（nil 表示注销）。
func RegisterEmbedder(d *db.DB, e Embedder) {
	embedderMu.Lock()
	defer embedderMu.Unlock()
	if e == nil {
		delete(embedders, d)
	} else {
		embedders[d] = e
	}
	vecCacheMu.Lock()
	delete(vecCaches, d)
	vecCacheMu.Unlock()
}

func getEmbedder(d *db.DB) Embedder {
	embedderMu.RLock()
	defer embedderMu.RUnlock()
	return embedders[d]
}

func loadVecs(d *db.DB, model string) []db.EmbeddingVec {
	count, maxUpd := d.EmbeddingStats(model)
	if count == 0 {
		return nil
	}
	vecCacheMu.Lock()
	defer vecCacheMu.Unlock()
	if c := vecCaches[d]; c != nil && c.model == model && c.count == count && c.maxUpdated == maxUpd {
		return c.vecs
	}
	vecs, err := d.LoadEmbeddings(model)
	if err != nil {
		return nil
	}
	vecCaches[d] = &vecCache{model: model, count: count, maxUpdated: maxUpd, vecs: vecs}
	return vecs
}

func cosine32(a, b []float32) float64 {
	n := len(a)
	if len(b) != n || n == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// semanticHit 语义近邻。
type semanticHit struct {
	key string
	sim float64
}

func semanticNeighbors(d *db.DB, query string, allowTypes, products map[string]bool, topK int) []semanticHit {
	e := getEmbedder(d)
	if e == nil || strings.TrimSpace(query) == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	qv, model, err := e.EmbedQuery(ctx, trimRunes(query, db.EmbeddingTextMaxRunes))
	if err != nil || len(qv) == 0 || model == "" {
		return nil
	}
	vecs := loadVecs(d, model)
	if len(vecs) == 0 {
		return nil
	}
	hits := make([]semanticHit, 0, len(vecs))
	for _, v := range vecs {
		if len(products) > 0 && !products[v.ProductEnid] {
			continue
		}
		if len(allowTypes) > 0 && !allowTypes[v.DocType] {
			continue
		}
		if s := cosine32(qv, v.Vec); s > 0 {
			hits = append(hits, semanticHit{key: v.DocKey, sim: s})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].sim > hits[j].sim })
	if len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}

// materializeEmbDoc 将语义近邻（不在词法语料中）按 doc_key 加载为语料文档。
func materializeEmbDoc(d *db.DB, key string, prodCache map[string]db.Product) (corpusDoc, bool) {
	docType, id := splitKindEnid(key)
	getProd := func(enid string) db.Product {
		if p, ok := prodCache[enid]; ok {
			return p
		}
		p, _ := d.GetProduct(enid)
		prodCache[enid] = p
		return p
	}
	switch docType {
	case "article":
		kind, enid := splitKindEnid(id)
		a, err := d.GetArticle(kind, enid)
		if err != nil {
			return corpusDoc{}, false
		}
		p := getProd(a.ProductEnid)
		return articleDoc(kind, enid, a.ProductEnid, p.Title, a.Title, p.Author, a.Summary, a.PlainText, a.UpdatedAt, nil), true
	case "ebook_chapter":
		enid, ch := splitKindEnid(id)
		c, err := d.GetEbookChapterText(enid, ch)
		if err != nil {
			return corpusDoc{}, false
		}
		return ebookChapterDoc(enid, ch, c.BookTitle, c.ChapterTitle, c.Author, c.PlainText, c.UpdatedAt, nil), true
	case "highlight":
		h, err := d.GetHighlight(id)
		if err != nil {
			return corpusDoc{}, false
		}
		return highlightDoc(h), true
	case "mental_model":
		m, err := d.GetMentalModel(id)
		if err != nil {
			return corpusDoc{}, false
		}
		return mentalModelDoc(m), true
	}
	return corpusDoc{}, false
}

// fuseSemantic 当向量检索启用且已有向量时，用余弦近邻排序与词法 RRF 排序再做一次 RRF 融合；
// 未启用 / 无向量 / 请求失败时原样返回（0 报错平滑回退）。
func fuseSemantic(d *db.DB, query string, ranked []scoredDoc, corpus []corpusDoc, opts corpusOptions, keep func(corpusDoc) bool) []scoredDoc {
	allow := map[string]bool{"article": true, "ebook_chapter": true, "highlight": true}
	if opts.includeExtras {
		allow["mental_model"] = true
	}
	sem := semanticNeighbors(d, query, allow, opts.productFilter, 60)
	if len(sem) == 0 {
		return ranked
	}
	const rrfK = 60.0
	byID := map[string]int{}
	out := make([]scoredDoc, 0, len(ranked)+len(sem))
	for i, r := range ranked {
		r.rrfScore = 1.0 / (rrfK + float64(i+1))
		byID[r.doc.id] = len(out)
		out = append(out, r)
	}
	corpusByEmb := map[string]corpusDoc{}
	for _, c := range corpus {
		if c.embKey != "" {
			corpusByEmb[c.embKey] = c
		}
	}
	prodCache := map[string]db.Product{}
	for rank, h := range sem {
		doc, ok := corpusByEmb[h.key]
		if !ok {
			doc, ok = materializeEmbDoc(d, h.key, prodCache)
			if !ok {
				continue
			}
		}
		if len(opts.productFilter) > 0 && !opts.productFilter[doc.productEnid] {
			continue
		}
		if keep != nil && !keep(doc) {
			continue
		}
		add := 1.0 / (rrfK + float64(rank+1))
		if idx, exists := byID[doc.id]; exists {
			out[idx].rrfScore += add
			continue
		}
		disp := math.Round(h.sim*1000.0) / 10.0
		if disp > 99 {
			disp = 99
		}
		byID[doc.id] = len(out)
		out = append(out, scoredDoc{doc: doc, cosSim: h.sim, rrfScore: add, displayScore: disp, matchedTerms: []string{}})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].rrfScore > out[j].rrfScore })
	return out
}
