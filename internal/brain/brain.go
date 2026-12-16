// Package brain 实现纯 Go 本地双语混合检索引擎（CJK bigram/trigram + 英文切词 + TF-IDF 余弦 + RRF 融合），
// 驱动「无感知识关联（Ambient Connections）」、「问我的整个书房」跨课检索与本地 MCP Server 知识检索。
package brain

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"dedao-learn/internal/db"
)

// Connection 无感知识关联结果（GET /api/brain/connections）。
type Connection struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"` // "highlight" | "article" | "elite"
	ProductEnid  string   `json:"productEnid"`
	ProductTitle string   `json:"productTitle"`
	LessonKind   string   `json:"lessonKind"`
	LessonEnid   string   `json:"lessonEnid"`
	LessonTitle  string   `json:"lessonTitle"`
	Author       string   `json:"author"`
	BlockIndex   int      `json:"blockIndex"`
	Quote        string   `json:"quote"`
	Note         string   `json:"note"`
	Score        float64  `json:"score"`
	MatchedTerms []string `json:"matchedTerms"`
	CreatedAt    int64    `json:"createdAt"`
}

// AskCitation 「问我的整个书房」跨课引用条目（SSE 首帧 citations）。
type AskCitation struct {
	Index        int     `json:"index"` // 1-based，对应正文中 [1][2]
	Kind         string  `json:"kind"`  // "highlight" | "article" | "elite"
	ID           string  `json:"id"`
	ProductEnid  string  `json:"productEnid"`
	ProductTitle string  `json:"productTitle"`
	LessonKind   string  `json:"lessonKind"`
	LessonEnid   string  `json:"lessonEnid"`
	LessonTitle  string  `json:"lessonTitle"`
	Author       string  `json:"author"`
	BlockIndex   int     `json:"blockIndex"`
	Snippet      string  `json:"snippet"`
	Score        float64 `json:"score"`
}

// SearchHit MCP / 本地全库混合检索命中条目。
type SearchHit struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"` // "highlight" | "article" | "elite" | "product"
	ProductEnid  string   `json:"productEnid"`
	ProductTitle string   `json:"productTitle"`
	LessonKind   string   `json:"lessonKind,omitempty"`
	LessonEnid   string   `json:"lessonEnid,omitempty"`
	LessonTitle  string   `json:"lessonTitle,omitempty"`
	Author       string   `json:"author,omitempty"`
	BlockIndex   int      `json:"blockIndex,omitempty"`
	Snippet      string   `json:"snippet"`
	Score        float64  `json:"score"`
	MatchedTerms []string `json:"matchedTerms"`
}

var stopwords = map[string]struct{}{
	"the": {}, "and": {}, "for": {}, "that": {}, "this": {}, "with": {}, "from": {}, "have": {},
	"are": {}, "was": {}, "were": {}, "not": {}, "but": {}, "you": {}, "your": {}, "our": {},
	"their": {}, "about": {}, "into": {}, "more": {}, "can": {}, "will": {}, "just": {}, "what": {},
	"when": {}, "how": {}, "why": {}, "all": {}, "one": {}, "out": {}, "use": {}, "using": {},
	"http": {}, "https": {}, "www": {}, "com": {},
	"我们": {}, "你们": {}, "他们": {}, "这个": {}, "那个": {}, "一个": {}, "可以": {}, "不是": {},
	"没有": {}, "已经": {}, "就是": {}, "进行": {}, "通过": {}, "以及": {}, "因为": {}, "所以": {},
	"如果": {}, "但是": {}, "还是": {}, "什么": {}, "如何": {}, "怎么": {}, "自己": {}, "时候": {},
	"需要": {}, "非常": {}, "可能": {}, "应该": {}, "文章": {}, "内容": {}, "阅读": {}, "笔记": {},
	"其实": {}, "非常多": {}, "东西": {}, "问题": {}, "一种": {}, "这样": {}, "那样": {}, "里面": {},
	"今天": {}, "老师": {}, "课程": {}, "得到": {},
}

func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF)
}

// ExtractTerms 提取双语语义词项：英文/ASCII 单词（>=2 字符）+ 中文 bigram 与 trigram，自动去停用词。
func ExtractTerms(text string) []string {
	var terms []string
	var asciiBuf strings.Builder
	var cjkRun []rune

	flushASCII := func() {
		if asciiBuf.Len() >= 2 {
			low := strings.ToLower(asciiBuf.String())
			if _, isStop := stopwords[low]; !isStop && !isAllDigits(low) {
				terms = append(terms, low)
			}
		}
		asciiBuf.Reset()
	}
	flushCJK := func() {
		n := len(cjkRun)
		if n >= 2 {
			for i := 0; i+1 < n; i++ {
				s := string(cjkRun[i : i+2])
				if _, isStop := stopwords[s]; !isStop {
					terms = append(terms, s)
				}
			}
		}
		if n >= 3 {
			for i := 0; i+2 < n; i++ {
				s := string(cjkRun[i : i+3])
				if _, isStop := stopwords[s]; !isStop {
					terms = append(terms, s)
				}
			}
		}
		cjkRun = cjkRun[:0]
	}

	count := 0
	for _, r := range text {
		if count >= 12000 {
			break
		}
		count++
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			if len(cjkRun) > 0 {
				flushCJK()
			}
			asciiBuf.WriteRune(r)
		} else if isCJK(r) {
			if asciiBuf.Len() > 0 {
				flushASCII()
			}
			cjkRun = append(cjkRun, r)
		} else {
			if asciiBuf.Len() > 0 {
				flushASCII()
			}
			if len(cjkRun) > 0 {
				flushCJK()
			}
		}
	}
	flushASCII()
	flushCJK()
	return terms
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func termFreq(terms []string) map[string]float64 {
	tf := make(map[string]float64, len(terms)/2+1)
	for _, t := range terms {
		tf[t] += 1.0
	}
	for k, v := range tf {
		tf[k] = 1.0 + math.Log(v)
	}
	return tf
}

func scoreTFIDFCosine(qTF, dTF, idf map[string]float64) (float64, []string) {
	var dot, qNorm, dNorm float64
	type pair struct {
		term   string
		weight float64
	}
	var matched []pair

	for t, qw := range qTF {
		w, ok := idf[t]
		if !ok {
			w = 1.5
		}
		qv := qw * w
		qNorm += qv * qv
		if dw, has := dTF[t]; has {
			dv := dw * w
			prod := qv * dv
			dot += prod
			matched = append(matched, pair{term: t, weight: prod})
		}
	}
	for t, dw := range dTF {
		w, ok := idf[t]
		if !ok {
			w = 1.5
		}
		dv := dw * w
		dNorm += dv * dv
	}
	if dot <= 0 || qNorm <= 0 || dNorm <= 0 {
		return 0, nil
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].weight == matched[j].weight {
			return len(matched[i].term) > len(matched[j].term)
		}
		return matched[i].weight > matched[j].weight
	})
	top := make([]string, 0, 5)
	seenSub := make(map[string]struct{}, 5)
	for _, p := range matched {
		if _, dup := seenSub[p.term]; dup {
			continue
		}
		seenSub[p.term] = struct{}{}
		top = append(top, p.term)
		if len(top) >= 5 {
			break
		}
	}
	return dot / (math.Sqrt(qNorm) * math.Sqrt(dNorm)), top
}

type corpusDoc struct {
	id           string
	kind         string // "highlight" | "article" | "elite" | "product"
	productEnid  string
	productTitle string
	lessonKind   string
	lessonEnid   string
	lessonTitle  string
	author       string
	blockIndex   int
	quote        string
	note         string
	searchText   string
	titleText    string
	createdAt    int64
	boost        float64
}

type scoredDoc struct {
	doc          corpusDoc
	cosSim       float64
	lexScore     float64
	rrfScore     float64
	displayScore float64
	matchedTerms []string
}

func rankCorpus(queryText string, docs []corpusDoc, minSim float64) []scoredDoc {
	qTerms := ExtractTerms(queryText)
	if len(qTerms) == 0 || len(docs) == 0 {
		return nil
	}
	qTF := termFreq(qTerms)
	queryLow := strings.ToLower(strings.TrimSpace(queryText))
	queryTokens := extractQueryPhrases(queryText)

	docTFs := make([]map[string]float64, len(docs))
	df := make(map[string]int, 512)
	for i, d := range docs {
		terms := ExtractTerms(d.searchText)
		if len(terms) == 0 {
			continue
		}
		tf := termFreq(terms)
		docTFs[i] = tf
		for k := range tf {
			df[k]++
		}
	}
	nDocs := float64(maxInt(len(docs), 1))
	idf := make(map[string]float64, len(df))
	for k, c := range df {
		idf[k] = math.Log((nDocs+1.0)/(float64(c)+1.0)) + 1.0
	}

	var candidates []scoredDoc
	for i, d := range docs {
		dTF := docTFs[i]
		if len(dTF) == 0 {
			continue
		}
		cosSim, matched := scoreTFIDFCosine(qTF, dTF, idf)
		lex := computeLexicalScore(queryLow, queryTokens, d.titleText, d.searchText)
		if cosSim < minSim && lex <= 0 {
			continue
		}
		if len(matched) == 0 && lex > 0 {
			for _, tok := range queryTokens {
				if strings.Contains(strings.ToLower(d.searchText), tok) {
					matched = append(matched, tok)
					if len(matched) >= 4 {
						break
					}
				}
			}
		}
		if len(matched) == 0 {
			continue
		}
		boost := d.boost
		if boost <= 0 {
			boost = 1.0
		}
		candidates = append(candidates, scoredDoc{
			doc:          d,
			cosSim:       cosSim * boost,
			lexScore:     lex * boost,
			matchedTerms: matched,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	// RRF 融合：结合 TF-IDF 余弦排序与精确/标题词面排序
	const rrfK = 60.0
	cosOrder := make([]int, len(candidates))
	lexOrder := make([]int, len(candidates))
	for i := range candidates {
		cosOrder[i] = i
		lexOrder[i] = i
	}
	sort.Slice(cosOrder, func(a, b int) bool {
		return candidates[cosOrder[a]].cosSim > candidates[cosOrder[b]].cosSim
	})
	sort.Slice(lexOrder, func(a, b int) bool {
		return candidates[lexOrder[a]].lexScore > candidates[lexOrder[b]].lexScore
	})

	for rank, idx := range cosOrder {
		candidates[idx].rrfScore += 1.0 / (rrfK + float64(rank+1))
	}
	for rank, idx := range lexOrder {
		if candidates[idx].lexScore > 0 {
			candidates[idx].rrfScore += 0.85 / (rrfK + float64(rank+1))
		}
	}

	for i := range candidates {
		raw := (candidates[i].cosSim*100.0 + candidates[i].lexScore*12.0)
		if raw > 99.0 {
			raw = 99.0
		}
		if raw < 1.0 && candidates[i].rrfScore > 0 {
			raw = math.Round(candidates[i].rrfScore*1000.0) / 10.0
		}
		candidates[i].displayScore = math.Round(raw*10.0) / 10.0
	}

	sort.Slice(candidates, func(i, j int) bool {
		if math.Abs(candidates[i].rrfScore-candidates[j].rrfScore) > 1e-9 {
			return candidates[i].rrfScore > candidates[j].rrfScore
		}
		if candidates[i].cosSim != candidates[j].cosSim {
			return candidates[i].cosSim > candidates[j].cosSim
		}
		return candidates[i].doc.createdAt > candidates[j].doc.createdAt
	})
	return candidates
}

func extractQueryPhrases(q string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	}) {
		f = strings.TrimSpace(f)
		if utf8.RuneCountInString(f) >= 2 {
			out = append(out, f)
		}
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func computeLexicalScore(queryLow string, phrases []string, title, body string) float64 {
	if queryLow == "" {
		return 0
	}
	titleLow := strings.ToLower(title)
	bodyLow := strings.ToLower(body)
	var score float64
	if utf8.RuneCountInString(queryLow) >= 2 && utf8.RuneCountInString(queryLow) <= 40 {
		if strings.Contains(titleLow, queryLow) {
			score += 3.0
		} else if strings.Contains(bodyLow, queryLow) {
			score += 1.8
		}
	}
	for _, p := range phrases {
		if strings.Contains(titleLow, p) {
			score += 1.2
		} else if strings.Contains(bodyLow, p) {
			score += 0.5
		}
	}
	return score
}

func loadKnowledgeCorpus(d *db.DB, includeProducts bool, productFilter map[string]bool) ([]corpusDoc, error) {
	var docs []corpusDoc

	hls, _, err := d.ListHighlights(db.HighlightFilter{Limit: 800})
	if err == nil {
		for _, h := range hls {
			if len(productFilter) > 0 && !productFilter[h.ProductEnid] {
				continue
			}
			docs = append(docs, corpusDoc{
				id:           h.ID,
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
			})
		}
	}

	arts, err := d.ListCachedArticleDocs(500)
	if err == nil {
		for _, a := range arts {
			if len(productFilter) > 0 && !productFilter[a.ProductEnid] {
				continue
			}
			body := strings.TrimSpace(a.PlainText)
			if body == "" {
				body = strings.TrimSpace(a.Summary)
			}
			if body == "" {
				continue
			}
			docs = append(docs, corpusDoc{
				id:           a.Kind + ":" + a.Enid,
				kind:         "article",
				productEnid:  a.ProductEnid,
				productTitle: a.ProductTitle,
				lessonKind:   a.Kind,
				lessonEnid:   a.Enid,
				lessonTitle:  a.LessonTitle,
				author:       a.Author,
				blockIndex:   0,
				quote:        trimRunes(body, 220),
				titleText:    a.ProductTitle + " " + a.LessonTitle,
				searchText:   a.LessonTitle + " " + a.ProductTitle + " " + a.Author + " " + a.Summary + " " + trimRunes(body, 3600),
				createdAt:    a.UpdatedAt,
				boost:        1.0,
			})
		}
	}

	elites, err := d.ListAllElites(500)
	if err == nil {
		for _, e := range elites {
			if len(productFilter) > 0 && !productFilter[e.ProductEnid] {
				continue
			}
			docs = append(docs, corpusDoc{
				id:           fmt.Sprintf("elite:%s:%s:%d", e.Kind, e.Enid, e.Idx),
				kind:         "elite",
				productEnid:  e.ProductEnid,
				productTitle: e.ProductTitle,
				lessonKind:   e.Kind,
				lessonEnid:   e.Enid,
				lessonTitle:  e.LessonTitle,
				author:       e.Author,
				blockIndex:   0,
				quote:        strings.TrimSpace(e.Text),
				titleText:    e.ProductTitle + " " + e.LessonTitle,
				searchText:   e.Text + " " + e.LessonTitle + " " + e.ProductTitle + " " + e.Author,
				boost:        1.08,
			})
		}
	}

	if includeProducts {
		prods, err := d.ListProducts("")
		if err == nil {
			for _, p := range prods {
				if len(productFilter) > 0 && !productFilter[p.Enid] {
					continue
				}
				docs = append(docs, corpusDoc{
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
		}
	}

	return docs, nil
}

// FindConnections 阅读某讲或给定一段思考时，从其他课程/书籍的划线、笔记和已缓存文稿中召回最相关的旧知（排除当前同一讲）。
func FindConnections(d *db.DB, kind, enid, text string, limit int) ([]Connection, error) {
	if limit <= 0 || limit > 30 {
		limit = 8
	}
	kind = strings.TrimSpace(kind)
	enid = strings.TrimSpace(enid)

	var seedParts []string
	if enid != "" {
		var art db.ArticleRow
		var err error
		if kind == "odob" {
			art, err = d.GetOdobArticle(enid)
		} else {
			if kind == "" {
				kind = "course"
			}
			art, err = d.GetArticle(kind, enid)
		}
		if err == nil {
			seedParts = append(seedParts, art.Title, art.Summary, trimRunes(art.PlainText, 3000))
			if art.Kind != "" {
				kind = art.Kind
			}
			if art.Enid != "" {
				enid = art.Enid
			}
		}
	}
	if strings.TrimSpace(text) != "" {
		seedParts = append(seedParts, text)
	}
	seedText := strings.TrimSpace(strings.Join(seedParts, "\n"))
	if seedText == "" {
		return []Connection{}, nil
	}

	corpus, err := loadKnowledgeCorpus(d, false, nil)
	if err != nil {
		return nil, err
	}
	// 排除当前同一讲
	filtered := make([]corpusDoc, 0, len(corpus))
	for _, c := range corpus {
		if enid != "" && c.lessonEnid == enid && (kind == "" || c.lessonKind == kind) {
			continue
		}
		filtered = append(filtered, c)
	}

	ranked := rankCorpus(seedText, filtered, 0.04)
	if len(ranked) == 0 {
		return []Connection{}, nil
	}

	// 保证跨课程/跨讲多样性：同一门课最多 2 条，同一讲最多 1 条
	perProduct := map[string]int{}
	perLesson := map[string]int{}
	out := make([]Connection, 0, limit)
	for _, r := range ranked {
		lKey := r.doc.lessonKind + ":" + r.doc.lessonEnid
		if r.doc.lessonEnid != "" && perLesson[lKey] >= 1 {
			continue
		}
		if r.doc.productEnid != "" && perProduct[r.doc.productEnid] >= 2 {
			continue
		}
		perLesson[lKey]++
		if r.doc.productEnid != "" {
			perProduct[r.doc.productEnid]++
		}
		quote := r.doc.quote
		if r.doc.kind == "article" {
			quote = extractRelevantSnippet(r.doc.searchText, r.matchedTerms, 180)
		}
		out = append(out, Connection{
			ID:           r.doc.id,
			Kind:         r.doc.kind,
			ProductEnid:  r.doc.productEnid,
			ProductTitle: r.doc.productTitle,
			LessonKind:   r.doc.lessonKind,
			LessonEnid:   r.doc.lessonEnid,
			LessonTitle:  r.doc.lessonTitle,
			Author:       r.doc.author,
			BlockIndex:   r.doc.blockIndex,
			Quote:        quote,
			Note:         r.doc.note,
			Score:        r.displayScore,
			MatchedTerms: r.matchedTerms,
			CreatedAt:    r.doc.createdAt,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// SearchLibrary 跨课程、听书、电子书、划线、划重点混合检索（供 MCP search_library 使用）。
func SearchLibrary(d *db.DB, query string, limit int) ([]SearchHit, error) {
	if limit <= 0 || limit > 50 {
		limit = 12
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchHit{}, nil
	}
	corpus, err := loadKnowledgeCorpus(d, true, nil)
	if err != nil {
		return nil, err
	}
	ranked := rankCorpus(query, corpus, 0.03)
	out := make([]SearchHit, 0, minInt(len(ranked), limit))
	for _, r := range ranked {
		snip := r.doc.quote
		if r.doc.kind == "article" {
			snip = extractRelevantSnippet(r.doc.searchText, r.matchedTerms, 200)
		}
		if r.doc.note != "" {
			snip = snip + "（笔记：" + trimRunes(r.doc.note, 80) + "）"
		}
		out = append(out, SearchHit{
			ID:           r.doc.id,
			Kind:         r.doc.kind,
			ProductEnid:  r.doc.productEnid,
			ProductTitle: r.doc.productTitle,
			LessonKind:   r.doc.lessonKind,
			LessonEnid:   r.doc.lessonEnid,
			LessonTitle:  r.doc.lessonTitle,
			Author:       r.doc.author,
			BlockIndex:   r.doc.blockIndex,
			Snippet:      snip,
			Score:        r.displayScore,
			MatchedTerms: r.matchedTerms,
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// RetrieveForAsk 为「问我的整个书房」召回跨课程 Top-K 片段（尽量覆盖多个不同课程/讲师）。
func RetrieveForAsk(d *db.DB, question string, productEnids []string, limit int) ([]AskCitation, error) {
	if limit <= 0 || limit > 20 {
		limit = 10
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return []AskCitation{}, nil
	}
	var filter map[string]bool
	if len(productEnids) > 0 {
		filter = make(map[string]bool, len(productEnids))
		for _, pe := range productEnids {
			if t := strings.TrimSpace(pe); t != "" {
				filter[t] = true
			}
		}
	}
	corpus, err := loadKnowledgeCorpus(d, false, filter)
	if err != nil {
		return nil, err
	}
	ranked := rankCorpus(question, corpus, 0.02)
	if len(ranked) == 0 {
		return []AskCitation{}, nil
	}

	// 两轮挑选：第一轮每门课最多 2 条，确保多视角覆盖；若不足 limit 再补齐
	selected := make([]scoredDoc, 0, limit)
	usedIdx := make(map[int]bool, limit)
	perProd := map[string]int{}
	for i, r := range ranked {
		if r.doc.productEnid != "" && perProd[r.doc.productEnid] >= 2 {
			continue
		}
		perProd[r.doc.productEnid]++
		selected = append(selected, r)
		usedIdx[i] = true
		if len(selected) >= limit {
			break
		}
	}
	if len(selected) < limit {
		for i, r := range ranked {
			if usedIdx[i] {
				continue
			}
			selected = append(selected, r)
			if len(selected) >= limit {
				break
			}
		}
	}

	out := make([]AskCitation, 0, len(selected))
	for i, r := range selected {
		snip := r.doc.quote
		if r.doc.kind == "article" {
			snip = extractRelevantSnippet(r.doc.searchText, r.matchedTerms, 240)
		}
		if r.doc.note != "" {
			snip = snip + "\n个人笔记：" + trimRunes(r.doc.note, 120)
		}
		out = append(out, AskCitation{
			Index:        i + 1,
			Kind:         r.doc.kind,
			ID:           r.doc.id,
			ProductEnid:  r.doc.productEnid,
			ProductTitle: r.doc.productTitle,
			LessonKind:   r.doc.lessonKind,
			LessonEnid:   r.doc.lessonEnid,
			LessonTitle:  r.doc.lessonTitle,
			Author:       r.doc.author,
			BlockIndex:   r.doc.blockIndex,
			Snippet:      snip,
			Score:        r.displayScore,
		})
	}
	return out, nil
}

func extractRelevantSnippet(text string, terms []string, maxRunes int) string {
	flat := strings.Join(strings.Fields(text), " ")
	runes := []rune(flat)
	if len(runes) <= maxRunes {
		return flat
	}
	lower := strings.ToLower(flat)
	bestByte := -1
	for _, t := range terms {
		if idx := strings.Index(lower, strings.ToLower(t)); idx >= 0 && (bestByte < 0 || idx < bestByte) {
			bestByte = idx
		}
	}
	startRune := 0
	if bestByte > 0 {
		posRune := utf8.RuneCountInString(lower[:bestByte])
		if posRune > maxRunes/4 {
			startRune = posRune - maxRunes/4
		}
	}
	endRune := startRune + maxRunes
	if endRune > len(runes) {
		endRune = len(runes)
		startRune = maxInt(0, endRune-maxRunes)
	}
	prefix, suffix := "", ""
	if startRune > 0 {
		prefix = "…"
	}
	if endRune < len(runes) {
		suffix = "…"
	}
	return prefix + string(runes[startRune:endRune]) + suffix
}

func trimRunes(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxRunes {
		return string(r)
	}
	return string(r[:maxRunes]) + "…"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
