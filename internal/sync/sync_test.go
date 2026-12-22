package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	gosync "sync"
	"testing"
	"time"

	"dedao-learn/internal/db"
)

// countingTransport 包装任意 SyncTransport，用于统计 Get/Put/Delete 调用次数验证快路径跳过。
type countingTransport struct {
	inner       SyncTransport
	mu          gosync.Mutex
	getCount    int
	putCount    int
	deleteCount int
	putPaths    []string
}

func (c *countingTransport) Test(ctx context.Context) error { return c.inner.Test(ctx) }

func (c *countingTransport) Get(ctx context.Context, relPath string) ([]byte, string, bool, error) {
	c.mu.Lock()
	c.getCount++
	c.mu.Unlock()
	return c.inner.Get(ctx, relPath)
}

func (c *countingTransport) Put(ctx context.Context, relPath string, data []byte, expectedETag string) (string, error) {
	c.mu.Lock()
	c.putCount++
	c.putPaths = append(c.putPaths, relPath)
	c.mu.Unlock()
	return c.inner.Put(ctx, relPath, data, expectedETag)
}

func (c *countingTransport) Delete(ctx context.Context, relPath string) error {
	c.mu.Lock()
	c.deleteCount++
	c.mu.Unlock()
	return c.inner.Delete(ctx, relPath)
}

func (c *countingTransport) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.getCount = 0
	c.putCount = 0
	c.deleteCount = 0
	c.putPaths = nil
}

func (c *countingTransport) stats() (gets, puts int, putPaths []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.getCount, c.putCount, append([]string(nil), c.putPaths...)
}

// mockWebDAVServer 内存实现的 RFC 4918 WebDAV 测试服务端（支持 Basic Auth / PROPFIND / MKCOL / GET / HEAD / PUT / If-Match / DELETE）。
type mockWebDAVServer struct {
	mu       gosync.Mutex
	username string
	password string
	dirs     map[string]bool
	files    map[string]mockDAVFile
	seq      int
}

type mockDAVFile struct {
	data []byte
	etag string
}

func newMockWebDAVServer(user, pass string) (*httptest.Server, *mockWebDAVServer) {
	m := &mockWebDAVServer{
		username: user,
		password: pass,
		dirs:     map[string]bool{"/": true, "/dav": true},
		files:    map[string]mockDAVFile{},
	}
	srv := httptest.NewServer(m)
	return srv, m
}

func (m *mockWebDAVServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m.username != "" || m.password != "" {
		u, p, ok := r.BasicAuth()
		if !ok || u != m.username || p != m.password {
			w.Header().Set("WWW-Authenticate", `Basic realm="dedaosip-webdav"`)
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
			return
		}
	}

	cleanPath := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
	m.mu.Lock()
	defer m.mu.Unlock()

	switch r.Method {
	case "PROPFIND":
		if m.dirs[cleanPath] {
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`, cleanPath)
			return
		}
		if f, ok := m.files[cleanPath]; ok {
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.Header().Set("ETag", f.etag)
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>%s</d:href><d:propstat><d:prop><d:getetag>%s</d:getetag></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`, cleanPath, f.etag)
			return
		}
		w.WriteHeader(http.StatusNotFound)

	case "MKCOL":
		if m.dirs[cleanPath] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		parent := path.Dir(cleanPath)
		if !m.dirs[parent] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		m.dirs[cleanPath] = true
		w.WriteHeader(http.StatusCreated)

	case http.MethodGet, http.MethodHead:
		f, ok := m.files[cleanPath]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", f.etag)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(f.data)
		}

	case http.MethodPut:
		parent := path.Dir(cleanPath)
		if !m.dirs[parent] {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if ifMatch := strings.TrimSpace(r.Header.Get("If-Match")); ifMatch != "" {
			cur, ok := m.files[cleanPath]
			if !ok || cur.etag != ifMatch {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		m.seq++
		etag := fmt.Sprintf(`"v%d-%s"`, m.seq, SHA256Hex(body)[:12])
		_, existed := m.files[cleanPath]
		m.files[cleanPath] = mockDAVFile{data: body, etag: etag}
		w.Header().Set("ETag", etag)
		if existed {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}

	case http.MethodDelete:
		if _, ok := m.files[cleanPath]; !ok && !m.dirs[cleanPath] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(m.files, cleanPath)
		delete(m.dirs, cleanPath)
		w.WriteHeader(http.StatusNoContent)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func openTestDevice(t *testing.T, baseTime time.Time) (dir string, database *db.DB, eng *Engine, setNow func(time.Time)) {
	t.Helper()
	dir = t.TempDir()
	database, err := db.Open(dir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	var mu gosync.RWMutex
	cur := baseTime
	database.SetClock(func() time.Time {
		mu.RLock()
		defer mu.RUnlock()
		return cur
	})
	setNow = func(tm time.Time) {
		mu.Lock()
		cur = tm
		mu.Unlock()
	}
	eng = NewEngine(dir, database)
	return dir, database, eng, setNow
}

func TestLocalFolderTransportSafetyAndOptimisticLock(t *testing.T) {
	ctx := context.Background()
	cloudRoot := t.TempDir()

	tr, err := NewLocalFolderTransport(cloudRoot)
	if err != nil {
		t.Fatalf("NewLocalFolderTransport: %v", err)
	}
	if err := tr.Test(ctx); err != nil {
		t.Fatalf("Test: %v", err)
	}

	// 路径穿越与非法文件名校验
	badPaths := []string{
		"",
		"../secret.json",
		"foo/../../bar.json",
		"/etc/passwd",
		`a\b.json`,
		"CON.json",
		"aux",
		"bad:name.json",
		"sub/./file.json",
		"trailing.",
		"C:drive.json",
	}
	for _, p := range badPaths {
		if _, _, _, err := tr.Get(ctx, p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Get(%q) expected ErrInvalidPath, got %v", p, err)
		}
		if _, err := tr.Put(ctx, p, []byte("x"), ""); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Put(%q) expected ErrInvalidPath, got %v", p, err)
		}
		if err := tr.Delete(ctx, p); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Delete(%q) expected ErrInvalidPath, got %v", p, err)
		}
	}

	// 正常读写与 SHA-256 ETag + 乐观锁冲突检测
	etag1, err := tr.Put(ctx, "highlights.json", []byte(`{"v":1}`), "")
	if err != nil {
		t.Fatalf("Put v1: %v", err)
	}
	if etag1 != SHA256Hex([]byte(`{"v":1}`)) {
		t.Fatalf("etag mismatch: got %q", etag1)
	}
	// 验证文件落盘路径严格位于 <root>/_dedaosip/sync/highlights.json
	expectedPath := filepath.Join(cloudRoot, "_dedaosip", "sync", "highlights.json")
	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatalf("expected file at %s: %v", expectedPath, err)
	}

	data, gotETag, found, err := tr.Get(ctx, "highlights.json")
	if err != nil || !found || string(data) != `{"v":1}` || gotETag != etag1 {
		t.Fatalf("Get mismatch: found=%v data=%q etag=%q err=%v", found, string(data), gotETag, err)
	}

	if _, err := tr.Put(ctx, "highlights.json", []byte(`{"v":2}`), "wrong-etag"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on stale etag, got %v", err)
	}

	etag2, err := tr.Put(ctx, "highlights.json", []byte(`{"v":2}`), etag1)
	if err != nil || etag2 == etag1 {
		t.Fatalf("Put v2 failed: etag2=%q err=%v", etag2, err)
	}

	if err := tr.Delete(ctx, "highlights.json"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// 重复删除幂等
	if err := tr.Delete(ctx, "highlights.json"); err != nil {
		t.Fatalf("second Delete should be idempotent: %v", err)
	}
	_, _, found, err = tr.Get(ctx, "highlights.json")
	if err != nil || found {
		t.Fatalf("expected not found after delete: found=%v err=%v", found, err)
	}
}

func TestLocalFolderBidirectionalSyncTwoDevicesAllDomains(t *testing.T) {
	ctx := context.Background()
	t0 := time.Unix(1735689600, 0) // 2025-01-01 00:00:00 UTC
	cloudRoot := t.TempDir()

	// 模拟 macOS 端（Device A）与 Windows 端（Device B）各自独立 DataDir 共享同一云盘同步目录
	dirA, dbA, engA, setNowA := openTestDevice(t, t0)
	dirB, dbB, engB, setNowB := openTestDevice(t, t0)

	cfgA := DefaultConfig()
	cfgA.Enabled = true
	cfgA.Mode = ModeLocalFolder
	cfgA.LocalFolderPath = cloudRoot
	if _, err := engA.SaveConfig(cfgA); err != nil {
		t.Fatalf("SaveConfig A: %v", err)
	}
	if _, err := engB.SaveConfig(cfgA); err != nil {
		t.Fatalf("SaveConfig B: %v", err)
	}

	// Device A 写入全部 7 个域的初始数据
	hlA, err := dbA.CreateHighlight(db.Highlight{
		ProductEnid: "p1", ProductTitle: "商业洞察课", LessonKind: "course", LessonEnid: "l1", LessonTitle: "第1讲",
		Tags: []string{"组织", "管理"}, Anchor: &db.HighlightAnchor{BlockIndex: 3, Exact: "结构决定行为", EndOffset: 6, After: "。"},
		Author: "刘润", Text: "结构决定行为", Note: "macOS 初始想法", Color: "amber", IsQuote: true,
	})
	if err != nil {
		t.Fatalf("CreateHighlight A: %v", err)
	}
	actA, err := dbA.CreateActionItem(db.ActionItem{
		HighlightID: hlA.ID, ProductEnid: "p1", LessonEnid: "l1", Text: "本周落地复盘清单", DueDate: "2025-01-10",
	})
	if err != nil {
		t.Fatalf("CreateActionItem A: %v", err)
	}
	cardA, err := dbA.CreateReviewCard(db.ReviewCard{
		SourceType: "feynman", SourceID: "feynman:c1", ProductEnid: "p1", LessonEnid: "l1",
		Front: "什么是第一性原理？", Back: "回到事物最基本的条件拆解。",
	})
	if err != nil {
		t.Fatalf("CreateReviewCard A: %v", err)
	}
	topicA, err := dbA.CreateStudyTopic("AI 时代工作流", "跨课程专题研究")
	if err != nil {
		t.Fatalf("CreateStudyTopic A: %v", err)
	}
	if _, err := dbA.AddStudyTopicSource(db.StudyTopicSource{
		TopicID: topicA.ID, SourceKind: "lesson", ProductEnid: "p1", LessonKind: "course", LessonEnid: "l1",
		Title: "第1讲", Snippet: "核心洞察片段",
	}); err != nil {
		t.Fatalf("AddStudyTopicSource A: %v", err)
	}
	modelA, err := dbA.CreateMentalModel(db.MentalModel{
		Name: "二阶思维", Category: "决策", Summary: "不仅看直接结果，更看结果的结果",
		Boundaries: "复杂系统长周期决策", Pitfalls: "陷入过度推演",
	})
	if err != nil {
		t.Fatalf("CreateMentalModel A: %v", err)
	}
	threadA, err := dbA.SaveAIThread(db.AIThread{
		Kind: "brain", TargetKey: "global", Title: "如何搭建个人知识库",
		Messages: []db.AIThreadMessage{
			{Role: "user", Content: "怎么开始搭建？", CreatedAt: t0.Unix()},
			{Role: "assistant", Content: "先从每日划线与行动清单开始。", CreatedAt: t0.Unix()},
		},
		ProductEnids: []string{"p1"},
	})
	if err != nil {
		t.Fatalf("SaveAIThread A: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "MEMORY.md"), []byte("# 我的阅读记忆\n- 偏好先给结论\n"), 0o600); err != nil {
		t.Fatalf("write MEMORY.md A: %v", err)
	}
	_ = os.Chtimes(filepath.Join(dirA, "MEMORY.md"), t0, t0)

	// 1. Device A 推送到云盘
	resA1, err := engA.Run(ctx)
	if err != nil || resA1.Status != "ok" || resA1.Pushed == 0 {
		t.Fatalf("engA.Run #1: err=%v res=%+v", err, resA1)
	}

	// 验证快照文件格式符合 { version: 1, domain, updatedAt, items, tombstones }
	rawSnap, err := os.ReadFile(filepath.Join(cloudRoot, "_dedaosip", "sync", "highlights.json"))
	if err != nil {
		t.Fatalf("read highlights.json: %v", err)
	}
	var snap DomainSnapshot
	if err := json.Unmarshal(rawSnap, &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if snap.Version != 1 || snap.Domain != DomainHighlights || len(snap.Items) != 1 || snap.UpdatedAt != t0.Unix() {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// 2. Device B 拉取全部 7 个域
	resB1, err := engB.Run(ctx)
	if err != nil || resB1.Status != "ok" || resB1.Pulled < 7 {
		t.Fatalf("engB.Run #1: err=%v res=%+v", err, resB1)
	}

	// 校验 Device B 所有 7 个域的数据完整到达
	if gotHL, err := dbB.GetHighlight(hlA.ID); err != nil || gotHL.Note != "macOS 初始想法" || len(gotHL.Tags) != 2 || gotHL.Anchor == nil || *gotHL.Anchor != *hlA.Anchor {
		t.Fatalf("Device B highlight mismatch: %+v err=%v", gotHL, err)
	}
	if gotAct, err := dbB.GetActionItem(actA.ID); err != nil || gotAct.Text != "本周落地复盘清单" {
		t.Fatalf("Device B action mismatch: %+v err=%v", gotAct, err)
	}
	if gotCard, err := dbB.GetReviewCard(cardA.ID); err != nil || gotCard.Front != "什么是第一性原理？" {
		t.Fatalf("Device B review card mismatch: %+v err=%v", gotCard, err)
	}
	if gotTopic, err := dbB.GetStudyTopic(topicA.ID); err != nil || gotTopic.SourceCount != 1 {
		t.Fatalf("Device B topic mismatch: %+v err=%v", gotTopic, err)
	}
	if gotModel, err := dbB.GetMentalModel(modelA.ID); err != nil || gotModel.Name != "二阶思维" {
		t.Fatalf("Device B mental model mismatch: %+v err=%v", gotModel, err)
	}
	if gotThread, err := dbB.GetAIThread(threadA.ID); err != nil || len(gotThread.Messages) != 2 {
		t.Fatalf("Device B ai thread mismatch: %+v err=%v", gotThread, err)
	}
	if memB, err := os.ReadFile(filepath.Join(dirB, "MEMORY.md")); err != nil || !strings.Contains(string(memB), "偏好先给结论") {
		t.Fatalf("Device B MEMORY.md mismatch: %q err=%v", string(memB), err)
	}

	// 3. 时间前进 10 分钟：Device B 修改既有数据并新增条目，同时 Device A 新增另一条划线（双向合并）
	t1 := t0.Add(10 * time.Minute)
	setNowA(t1)
	setNowB(t1)

	newNote := "Windows 端补充的新想法"
	if _, err := dbB.UpdateHighlight(hlA.ID, db.HighlightPatch{Note: &newNote}); err != nil {
		t.Fatalf("UpdateHighlight B: %v", err)
	}
	doneStatus := "done"
	if _, err := dbB.UpdateActionItem(actA.ID, db.ActionItemPatch{Status: &doneStatus}); err != nil {
		t.Fatalf("UpdateActionItem B: %v", err)
	}
	ratedB, err := dbB.RateReviewCard(cardA.ID, 3)
	if err != nil {
		t.Fatalf("RateReviewCard B: %v", err)
	}
	livingDoc := "## 活文档\n已由 Windows 端更新"
	if _, err := dbB.UpdateStudyTopic(topicA.ID, db.StudyTopicPatch{LivingDoc: &livingDoc}); err != nil {
		t.Fatalf("UpdateStudyTopic B: %v", err)
	}
	if err := dbB.IncrementMentalModelUse([]string{modelA.ID}); err != nil {
		t.Fatalf("IncrementMentalModelUse B: %v", err)
	}
	if _, err := dbB.AppendAIThreadTurn(threadA.ID, "brain", "global", "下一步做什么？", "建立每周复盘习惯。", nil, []string{"p1"}); err != nil {
		t.Fatalf("AppendAIThreadTurn B: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "MEMORY.md"), []byte("# 我的阅读记忆\n- 偏好先给结论\n- Windows 端追加\n"), 0o600); err != nil {
		t.Fatalf("write MEMORY.md B: %v", err)
	}
	_ = os.Chtimes(filepath.Join(dirB, "MEMORY.md"), t1, t1)

	hlA2, err := dbA.CreateHighlight(db.Highlight{
		ProductEnid: "p2", LessonKind: "course", LessonEnid: "l2", Text: "macOS 离线新增划线",
	})
	if err != nil {
		t.Fatalf("CreateHighlight A2: %v", err)
	}

	// Device B 推送 -> Device A 双向同步（拉取 B 的修改 + 推送 A2）-> Device B 再拉取 A2
	if res, err := engB.Run(ctx); err != nil || res.Status != "ok" {
		t.Fatalf("engB.Run #2: err=%v res=%+v", err, res)
	}
	if res, err := engA.Run(ctx); err != nil || res.Status != "ok" {
		t.Fatalf("engA.Run #2: err=%v res=%+v", err, res)
	}
	if res, err := engB.Run(ctx); err != nil || res.Status != "ok" {
		t.Fatalf("engB.Run #3: err=%v res=%+v", err, res)
	}

	// 验证双端最终完全一致
	gotHLA, err := dbA.GetHighlight(hlA.ID)
	if err != nil || gotHLA.Note != newNote {
		t.Fatalf("Device A should receive B's highlight edit: %+v err=%v", gotHLA, err)
	}
	if _, err := dbB.GetHighlight(hlA2.ID); err != nil {
		t.Fatalf("Device B should receive A's new highlight %s: %v", hlA2.ID, err)
	}
	if gotActA, err := dbA.GetActionItem(actA.ID); err != nil || gotActA.Status != "done" || gotActA.CompletedAt == 0 {
		t.Fatalf("Device A should receive completed action: %+v err=%v", gotActA, err)
	}
	if gotCardA, err := dbA.GetReviewCard(cardA.ID); err != nil || gotCardA.Reps != ratedB.Reps || gotCardA.DueAt != ratedB.DueAt {
		t.Fatalf("Device A FSRS state mismatch: got=%+v wantReps=%d wantDue=%d err=%v", gotCardA, ratedB.Reps, ratedB.DueAt, err)
	}
	if gotTopicA, err := dbA.GetStudyTopic(topicA.ID); err != nil || gotTopicA.LivingDoc != livingDoc {
		t.Fatalf("Device A topic livingDoc mismatch: %+v err=%v", gotTopicA, err)
	}
	if gotModelA, err := dbA.GetMentalModel(modelA.ID); err != nil || gotModelA.UseCount != 1 {
		t.Fatalf("Device A model useCount mismatch: %+v err=%v", gotModelA, err)
	}
	if gotThreadA, err := dbA.GetAIThread(threadA.ID); err != nil || len(gotThreadA.Messages) != 4 {
		t.Fatalf("Device A ai thread messages mismatch: %+v err=%v", gotThreadA, err)
	}
	if memA, err := os.ReadFile(filepath.Join(dirA, "MEMORY.md")); err != nil || !strings.Contains(string(memA), "Windows 端追加") {
		t.Fatalf("Device A MEMORY.md mismatch: %q err=%v", string(memA), err)
	}
}

func TestDeletionTombstonesPreventResurrectionAndExpireAfter90Days(t *testing.T) {
	ctx := context.Background()
	t0 := time.Unix(1735689600, 0)
	cloudRoot := t.TempDir()

	dirA, dbA, engA, setNowA := openTestDevice(t, t0)
	dirB, dbB, engB, setNowB := openTestDevice(t, t0)

	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Mode = ModeLocalFolder
	cfg.LocalFolderPath = cloudRoot
	_, _ = engA.SaveConfig(cfg)
	_, _ = engB.SaveConfig(cfg)

	hl, err := dbA.CreateHighlight(db.Highlight{
		ProductEnid: "p1", LessonKind: "course", LessonEnid: "l1", Text: "待删除的划线",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "MEMORY.md"), []byte("初始记忆"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(dirA, "MEMORY.md"), t0, t0)

	// 双端同步基线
	if _, err := engA.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := engB.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := dbB.GetHighlight(hl.ID); err != nil {
		t.Fatalf("Device B missing baseline highlight: %v", err)
	}

	// Device A 在 t1 删除划线与 MEMORY.md（模拟常规硬删除，不触碰 schema）
	t1 := t0.Add(5 * time.Minute)
	setNowA(t1)
	setNowB(t1)

	if err := dbA.DeleteHighlight(hl.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dirA, "MEMORY.md")); err != nil {
		t.Fatal(err)
	}

	// Device A 同步：写入墓碑，不得复活！
	resA, err := engA.Run(ctx)
	if err != nil || resA.Status != "ok" {
		t.Fatalf("engA delete sync: err=%v res=%+v", err, resA)
	}
	if _, err := dbA.GetHighlight(hl.ID); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("highlight resurrected on Device A! err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dirA, "MEMORY.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("MEMORY.md resurrected on Device A! err=%v", err)
	}

	// Device B（仍持有旧记录）同步：墓碑 deletedAt >= updatedAt 生效，删除 B 端记录且不复活
	resB, err := engB.Run(ctx)
	if err != nil || resB.Status != "ok" {
		t.Fatalf("engB delete sync: err=%v res=%+v", err, resB)
	}
	if _, err := dbB.GetHighlight(hl.ID); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("highlight should be deleted on Device B! err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dirB, "MEMORY.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("MEMORY.md should be deleted on Device B! err=%v", err)
	}

	// 验证远端快照在 89 天内保留墓碑
	t89 := t1.Add(89 * 24 * time.Hour)
	setNowA(t89)
	rawSnap, err := os.ReadFile(filepath.Join(cloudRoot, "_dedaosip", "sync", "highlights.json"))
	if err != nil {
		t.Fatal(err)
	}
	var snap DomainSnapshot
	if err := json.Unmarshal(rawSnap, &snap); err != nil {
		t.Fatal(err)
	}
	if delAt, ok := snap.Tombstones[hl.ID]; !ok || delAt < t1.Unix() {
		t.Fatalf("expected tombstone for %s in snapshot, got %+v", hl.ID, snap.Tombstones)
	}

	// 推进到第 91 天并新增一条无关划线触发同步 -> 验证 90 天过期墓碑自动清理
	t91 := t1.Add(91 * 24 * time.Hour)
	setNowA(t91)
	if _, err := dbA.CreateHighlight(db.Highlight{
		ProductEnid: "p1", LessonKind: "course", LessonEnid: "l9", Text: "91天后的新划线",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := engA.Run(ctx); err != nil {
		t.Fatal(err)
	}
	rawSnap2, err := os.ReadFile(filepath.Join(cloudRoot, "_dedaosip", "sync", "highlights.json"))
	if err != nil {
		t.Fatal(err)
	}
	var snap2 DomainSnapshot
	if err := json.Unmarshal(rawSnap2, &snap2); err != nil {
		t.Fatal(err)
	}
	if _, stillThere := snap2.Tombstones[hl.ID]; stillThere {
		t.Fatalf("expected expired tombstone (>90d) to be pruned, got %+v", snap2.Tombstones)
	}
}

func TestSHA256FastPathSkipsUnchangedDomains(t *testing.T) {
	ctx := context.Background()
	t0 := time.Unix(1735689600, 0)
	cloudRoot := t.TempDir()

	dirA, dbA, engA, setNowA := openTestDevice(t, t0)
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Mode = ModeLocalFolder
	cfg.LocalFolderPath = cloudRoot

	if _, err := dbA.CreateHighlight(db.Highlight{
		ProductEnid: "p1", LessonKind: "course", LessonEnid: "l1", Text: "快路径测试划线",
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "MEMORY.md"), []byte("快路径记忆"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(dirA, "MEMORY.md"), t0, t0)

	localTr, err := NewLocalFolderTransport(cloudRoot)
	if err != nil {
		t.Fatal(err)
	}
	tr := &countingTransport{inner: localTr}

	// 首次同步：推送有数据的域（highlights + memory + 空 review_card 自动生成的 reviews）
	res1, err := engA.RunWithTransport(ctx, cfg, tr)
	if err != nil || res1.Status != "ok" {
		t.Fatalf("Run #1: err=%v res=%+v", err, res1)
	}
	_, puts1, _ := tr.stats()
	if puts1 == 0 {
		t.Fatalf("expected Put calls on initial sync")
	}

	// 第二次同步（无任何变更）：全部 7 个域必须走 ETag/SHA-256 快路径跳过，0 次 Put！
	tr.reset()
	res2, err := engA.RunWithTransport(ctx, cfg, tr)
	if err != nil || res2.Status != "ok" {
		t.Fatalf("Run #2: err=%v res=%+v", err, res2)
	}
	_, puts2, putPaths2 := tr.stats()
	if puts2 != 0 {
		t.Fatalf("expected 0 Put calls on unchanged sync, got %d (%v)", puts2, putPaths2)
	}
	if res2.Skipped != len(AllDomains) || res2.Pulled != 0 || res2.Pushed != 0 {
		t.Fatalf("expected all %d domains skipped, got %+v", len(AllDomains), res2)
	}

	// 仅修改 MEMORY.md：第三次同步只推送 memory.json（1 次 Put），其余 6 域全部跳过！
	t1 := t0.Add(time.Minute)
	setNowA(t1)
	if err := os.WriteFile(filepath.Join(dirA, "MEMORY.md"), []byte("快路径记忆-已更新"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(dirA, "MEMORY.md"), t1, t1)

	tr.reset()
	res3, err := engA.RunWithTransport(ctx, cfg, tr)
	if err != nil || res3.Status != "ok" {
		t.Fatalf("Run #3: err=%v res=%+v", err, res3)
	}
	_, puts3, putPaths3 := tr.stats()
	if puts3 != 1 || len(putPaths3) != 1 || putPaths3[0] != "memory.json" {
		t.Fatalf("expected only memory.json pushed, got puts=%d paths=%v", puts3, putPaths3)
	}
	if res3.Domains[DomainHighlights].Skipped != 1 || res3.Domains[DomainMemory].Skipped != 0 {
		t.Fatalf("unexpected domain skip counts: %+v", res3.Domains)
	}
}

func TestWebDAVEndToEndBidirectionalSyncAndPasswordRedaction(t *testing.T) {
	ctx := context.Background()
	secretPass := "Sup3r!Secret#Pass?99"
	davSrv, _ := newMockWebDAVServer("gundy@example.com", secretPass)
	defer davSrv.Close()

	t0 := time.Unix(1735689600, 0)
	_, dbA, engA, setNowA := openTestDevice(t, t0)
	_, dbB, engB, setNowB := openTestDevice(t, t0)

	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Mode = ModeWebDAV
	cfg.WebDAVURL = davSrv.URL + "/dav"
	cfg.WebDAVBasePath = "custom/dedaosip/sync"
	cfg.WebDAVUsername = "gundy@example.com"
	cfg.WebDAVPassword = secretPass

	saved, err := engA.SaveConfig(cfg)
	if err != nil {
		t.Fatalf("SaveConfig WebDAV: %v", err)
	}
	if _, err := engB.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig WebDAV B: %v", err)
	}

	// 验证 sync_config.json 权限为 0600（非 Windows）
	if runtime.GOOS != "windows" {
		info, err := os.Stat(engA.configPath())
		if err != nil {
			t.Fatalf("stat sync_config.json: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("sync_config.json perm want 0600, got %o", perm)
		}
	}

	// 验证 PublicConfig 脱敏：绝不包含明文密码且 hasPassword=true
	pubJSON, err := json.Marshal(saved.Public())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(pubJSON), secretPass) || !saved.Public().HasPassword {
		t.Fatalf("PublicConfig leaked password or wrong hasPassword: %s", string(pubJSON))
	}

	// 验证 UpdateConfig 留空密码保持原密码、clearPassword=true 清空密码
	emptyPass := ""
	kept, err := engA.UpdateConfig(ConfigUpdateRequest{WebDAVPassword: &emptyPass})
	if err != nil || kept.WebDAVPassword != secretPass {
		t.Fatalf("empty password should keep original password: err=%v hasPass=%v", err, kept.WebDAVPassword != "")
	}
	cleared, err := engA.UpdateConfig(ConfigUpdateRequest{ClearPassword: true})
	if err != nil || cleared.WebDAVPassword != "" || cleared.Public().HasPassword {
		t.Fatalf("clearPassword should clear password: err=%v pub=%+v", err, cleared.Public())
	}
	// 恢复密码供后续测试
	if _, err := engA.UpdateConfig(ConfigUpdateRequest{WebDAVPassword: &secretPass}); err != nil {
		t.Fatal(err)
	}

	// 验证错误凭据不会在错误文本中回显密码或 Basic Auth token
	wrongPass := "Wrong!Secret#Password777"
	badTr, err := NewWebDAVTransport(WebDAVConfig{
		Endpoint: cfg.WebDAVURL,
		BasePath: cfg.WebDAVBasePath,
		Username: "gundy@example.com",
		Password: wrongPass,
	})
	if err != nil {
		t.Fatal(err)
	}
	testErr := badTr.Test(ctx)
	if !errors.Is(testErr, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", testErr)
	}
	basicTok := base64.StdEncoding.EncodeToString([]byte("gundy@example.com:" + wrongPass))
	for _, needle := range []string{wrongPass, url.QueryEscape(wrongPass), basicTok} {
		if strings.Contains(testErr.Error(), needle) || strings.Contains(badTr.String(), needle) {
			t.Fatalf("secret leaked in error or String(): err=%q str=%q", testErr.Error(), badTr.String())
		}
	}

	// 连通性测试（递归 MKCOL 创建 custom/dedaosip/sync 并 PROPFIND 校验）
	if err := engA.TestConnection(ctx, nil); err != nil {
		t.Fatalf("WebDAV TestConnection failed: %v", err)
	}

	// Device A 写入数据并同步到 WebDAV
	hlA, err := dbA.CreateHighlight(db.Highlight{
		ProductEnid: "p_dav", LessonKind: "course", LessonEnid: "l_dav", Text: "WebDAV 端到端同步测试",
	})
	if err != nil {
		t.Fatal(err)
	}
	actA, err := dbA.CreateActionItem(db.ActionItem{Text: "配置坚果云 WebDAV"})
	if err != nil {
		t.Fatal(err)
	}

	resA, err := engA.Run(ctx)
	if err != nil || resA.Status != "ok" || resA.Pushed == 0 {
		t.Fatalf("WebDAV engA.Run #1: err=%v res=%+v", err, resA)
	}

	// Device B 从 WebDAV 拉取并验证
	resB, err := engB.Run(ctx)
	if err != nil || resB.Status != "ok" || resB.Pulled < 2 {
		t.Fatalf("WebDAV engB.Run #1: err=%v res=%+v", err, resB)
	}
	if gotHL, err := dbB.GetHighlight(hlA.ID); err != nil || gotHL.Text != "WebDAV 端到端同步测试" {
		t.Fatalf("WebDAV Device B highlight mismatch: %+v err=%v", gotHL, err)
	}
	if gotAct, err := dbB.GetActionItem(actA.ID); err != nil || gotAct.Text != "配置坚果云 WebDAV" {
		t.Fatalf("WebDAV Device B action mismatch: %+v err=%v", gotAct, err)
	}

	// Device B 删除行动项并在 t1 同步 -> Device A 同步后同样删除
	t1 := t0.Add(3 * time.Minute)
	setNowA(t1)
	setNowB(t1)
	if err := dbB.DeleteActionItem(actA.ID); err != nil {
		t.Fatal(err)
	}
	if res, err := engB.Run(ctx); err != nil || res.Status != "ok" {
		t.Fatalf("WebDAV engB delete sync: err=%v res=%+v", err, res)
	}
	if res, err := engA.Run(ctx); err != nil || res.Status != "ok" {
		t.Fatalf("WebDAV engA pull delete: err=%v res=%+v", err, res)
	}
	if _, err := dbA.GetActionItem(actA.ID); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("expected action deleted on Device A via WebDAV tombstone, err=%v", err)
	}

	// 校验 Status 返回正确且不含密码
	st := engA.Status()
	if !st.Enabled || st.Mode != ModeWebDAV || st.LastStatus != "ok" || st.LastSyncAt != t1.Unix() || st.Running {
		t.Fatalf("unexpected status: %+v", st)
	}
	if strings.Contains(st.LastError, secretPass) {
		t.Fatalf("secret leaked in status.LastError")
	}
}

func TestLegacyNoteKeepsMetadataAndExplicitClearPropagates(t *testing.T) {
	now := time.Unix(1790000000, 0)
	_, a, ea, setA := openTestDevice(t, now)
	_, b, eb, setB := openTestDevice(t, now)
	cfg := DefaultConfig()
	cfg.Enabled, cfg.Mode, cfg.LocalFolderPath = true, ModeLocalFolder, t.TempDir()
	run := func(e *Engine) {
		t.Helper()
		if _, err := e.SaveConfig(cfg); err != nil {
			t.Fatal(err)
		}
		if r, err := e.Run(context.Background()); err != nil || r.Status != "ok" {
			t.Fatal(err, r.Errors)
		}
	}
	h, err := a.CreateHighlight(db.Highlight{LessonEnid: "l", Text: "旧文", Tags: []string{"学习"}, Anchor: &db.HighlightAnchor{BlockIndex: 2, Exact: "新文", EndOffset: 2}})
	if err != nil {
		t.Fatal(err)
	}
	run(ea)
	// 模拟旧版只认识笔记正文、颜色和偏移，编辑后重新序列化快照。
	path := filepath.Join(cfg.LocalFolderPath, "_dedaosip", "sync", "highlights.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot DomainSnapshot
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	h.Tags, h.Anchor, h.Note, h.UpdatedAt = nil, nil, "来自旧版", now.Unix()+5
	snapshot.Items[0], err = json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	setA(now.Add(10 * time.Second))
	run(ea)
	setB(now.Add(15 * time.Second))
	run(eb)
	for _, d := range []*db.DB{a, b} {
		got, err := d.GetHighlight(h.ID)
		if err != nil || got.Note != h.Note || len(got.Tags) != 1 || got.Anchor == nil || got.Anchor.Exact != "新文" {
			t.Fatalf("旧端修改后丢失字段 %+v %v", got, err)
		}
	}
	if _, err = b.UpdateHighlight(h.ID, db.HighlightPatch{Tags: &[]string{}}); err != nil {
		t.Fatal(err)
	}
	run(eb)
	run(ea)
	got, err := a.GetHighlight(h.ID)
	if err != nil || len(got.Tags) != 0 || got.Anchor == nil {
		t.Fatalf("显式清空失败 %+v %v", got, err)
	}
}

func TestSyncSeparatesLearningAccounts(t *testing.T) {
	_, a, ea, _ := openTestDevice(t, time.Now())
	_, b, eb, _ := openTestDevice(t, time.Now())
	cfg := DefaultConfig()
	cfg.Enabled, cfg.Mode, cfg.LocalFolderPath = true, ModeLocalFolder, t.TempDir()
	run := func(d *db.DB, e *Engine, uid string, want int) {
		t.Helper()
		if err := d.ActivateLibrary(uid); err != nil {
			t.Fatal(err)
		}
		if _, err := e.SaveConfig(cfg); err != nil {
			t.Fatal(err)
		}
		if r, err := e.Run(context.Background()); err != nil || r.Status != "ok" {
			t.Fatal(err, r.Errors)
		}
		h, err := d.ExportHighlights("")
		if err != nil || len(h) != want {
			t.Fatal(uid, h, err)
		}
		actions, err := d.ListActionItems("all", "")
		if err != nil || len(actions) != want {
			t.Fatal(uid, actions, err)
		}
		cards, err := d.ListAllReviewCards("", -1)
		if err != nil || len(cards) != want {
			t.Fatal(uid, cards, err)
		}
	}
	if err := a.ActivateLibrary("A"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateHighlight(db.Highlight{Text: "A", LessonEnid: "l"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateActionItem(db.ActionItem{Text: "A"}); err != nil {
		t.Fatal(err)
	}
	run(a, ea, "A", 1)
	run(a, ea, "B", 0)
	run(b, eb, "B", 0)
	run(b, eb, "A", 1)
	run(b, eb, "", 0)
	run(a, ea, "A", 1)
}
