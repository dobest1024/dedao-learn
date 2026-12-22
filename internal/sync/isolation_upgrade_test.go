package sync

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"dedao-learn/internal/ai"
	"dedao-learn/internal/db"
)

func TestMultiDeviceUpgradeSyncWithLegacyOwnerEmpty(t *testing.T) {
	ctx := context.Background()
	sharedDir := t.TempDir()
	tr, err := NewLocalFolderTransport(sharedDir)
	if err != nil {
		t.Fatal(err)
	}

	// 设备 1：已登录 uid:acct_a，创建一条划线 hl_upgrade 并推送到共享目录
	dir1 := t.TempDir()
	db1, err := db.Open(dir1)
	if err != nil {
		t.Fatal(err)
	}
	defer db1.Close()
	if err := db1.ActivateLibrary("acct_a"); err != nil {
		t.Fatal(err)
	}
	if _, err := db1.CreateHighlight(db.Highlight{ID: "hl_upgrade", LessonEnid: "l1", Text: "新版设备1划线", Note: "更新笔记"}); err != nil {
		t.Fatal(err)
	}
	eng1 := NewEngine(dir1, db1)
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Mode = ModeLocalFolder
	cfg.LocalFolderPath = sharedDir
	if _, err := eng1.RunWithTransport(ctx, cfg, tr); err != nil {
		t.Fatalf("device 1 sync failed: %v", err)
	}

	// 设备 2：本地仍保留升级前 owner='' 且同 id='hl_upgrade' 的旧记录，然后登录 uid:acct_a 执行拉取
	dir2 := t.TempDir()
	db2, err := db.Open(dir2)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	// 空作用域写入 legacy owner='' 记录
	if _, err := db2.CreateHighlight(db.Highlight{ID: "hl_upgrade", LessonEnid: "l1", Text: "设备2旧owner空记录"}); err != nil {
		t.Fatal(err)
	}
	if err := db2.ActivateLibrary("acct_a"); err != nil {
		t.Fatal(err)
	}
	eng2 := NewEngine(dir2, db2)
	res2, err := eng2.RunWithTransport(ctx, cfg, tr)
	if err != nil {
		t.Fatalf("device 2 sync failed: %v", err)
	}
	if len(res2.Errors) > 0 || res2.Status != "ok" {
		t.Fatalf("device 2 sync should succeed without owner conflict, got %+v", res2)
	}
	got, err := db2.GetHighlight("hl_upgrade")
	if err != nil || got.Text != "新版设备1划线" {
		t.Fatalf("device 2 missing pulled highlight: %+v err=%v", got, err)
	}
}

func TestAllSevenDomainsAndConfigIsolatedByScope(t *testing.T) {
	ctx := context.Background()
	sharedDir := t.TempDir()
	tr, err := NewLocalFolderTransport(sharedDir)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	eng := NewEngine(dir, d)

	// 账号 A 配置 WebDAV 凭据并写入全部 7 域数据
	if err := d.ActivateLibrary("acct_a"); err != nil {
		t.Fatal(err)
	}
	cfgA := DefaultConfig()
	cfgA.Enabled = true
	cfgA.Mode = ModeWebDAV
	cfgA.WebDAVURL = "https://dav-a.example.com"
	cfgA.WebDAVUsername = "user_a"
	cfgA.WebDAVPassword = "secret_password_a"
	if _, err := eng.SaveConfig(cfgA); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateHighlight(db.Highlight{LessonEnid: "l1", Text: "A划线"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateActionItem(db.ActionItem{Text: "A行动"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateStudyTopic("A专题", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateMentalModel(db.MentalModel{Name: "A模型"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SaveAIThread(db.AIThread{Kind: "brain", TargetKey: "library", Title: "A线程", Messages: []db.AIThreadMessage{{Role: "user", Content: "hi"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ai.WriteMemoryForScope(dir, "uid:acct_a", "A专属记忆"); err != nil {
		t.Fatal(err)
	}
	localCfg := DefaultConfig()
	localCfg.Enabled = true
	localCfg.Mode = ModeLocalFolder
	localCfg.LocalFolderPath = sharedDir
	if _, err := eng.RunWithTransport(ctx, localCfg, tr); err != nil {
		t.Fatal(err)
	}

	// 切换到账号 B：不能读到 A 的 WebDAV 凭据；同步 7 域不拉取 A 的远端快照
	if err := d.ActivateLibrary("acct_b"); err != nil {
		t.Fatal(err)
	}
	loadedB, err := eng.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if loadedB.WebDAVURL != "" || loadedB.WebDAVUsername != "" || loadedB.WebDAVPassword != "" {
		t.Fatalf("account A WebDAV config leaked to B: %+v", loadedB)
	}
	resB, err := eng.RunWithTransport(ctx, localCfg, tr)
	if err != nil {
		t.Fatal(err)
	}
	if resB.Pulled != 0 {
		t.Fatalf("account B must not pull account A data across 7 domains: %+v", resB)
	}
	if memB, _ := ai.ReadMemoryForScope(dir, "uid:acct_b"); memB.Content != "" {
		t.Fatalf("account A memory leaked to B: %q", memB.Content)
	}
	// 切回 A 后仍可见原 WebDAV 凭据
	if err := d.ActivateLibrary("acct_a"); err != nil {
		t.Fatal(err)
	}
	loadedA, _ := eng.LoadConfig()
	if loadedA.WebDAVURL != "https://dav-a.example.com" || loadedA.WebDAVPassword != "secret_password_a" {
		t.Fatalf("account A config lost after switch: %+v", loadedA)
	}
}

func TestMergeHighlightMetadataAnchorAndRewriteCount(t *testing.T) {
	ctx := context.Background()
	loc := db.Highlight{
		ID: "h1", Text: "旧文本", BlockIndex: 2, StartOffset: 0, EndOffset: 3,
		Tags:   []string{"保留标签"},
		Anchor: &db.HighlightAnchor{BlockIndex: 2, StartOffset: 0, EndOffset: 3, Exact: "旧文本"},
	}
	rem := db.Highlight{
		ID: "h1", Text: "完全不同的新文本", BlockIndex: 9, StartOffset: 5, EndOffset: 13,
	}
	locRaw, _ := marshalHighlight(loc)
	remRawNoKeys, _ := json.Marshal(rem) // 模拟旧客户端无 tags/anchor 键
	merged := mergeHighlightMetadata(
		syncRecord{ID: "h1", Raw: locRaw, Hash: highlightHash(loc)},
		syncRecord{ID: "h1", Raw: remRawNoKeys, Hash: highlightHash(rem)},
		remRawNoKeys,
	)
	var out db.Highlight
	if err := json.Unmarshal(merged.Raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Tags) != 1 || out.Tags[0] != "保留标签" {
		t.Fatalf("expected tags inherited, got %+v", out.Tags)
	}
	if out.Anchor != nil {
		t.Fatalf("anchor must NOT be inherited when text and offsets changed: %+v", out.Anchor)
	}

	// 验证 remoteNeedsRewrite 触发 Put 时 res.Pushed > 0 而非 Skipped
	dir := t.TempDir()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetClock(func() time.Time { return time.Unix(1_800_000_000, 0) })
	if _, err := d.CreateHighlight(db.Highlight{ID: "h1", LessonEnid: "l1", Text: "旧文本", Tags: []string{"t1"}}); err != nil {
		t.Fatal(err)
	}
	shared := t.TempDir()
	tr, _ := NewLocalFolderTransport(shared)
	// 预先放一个缺少 tags/anchor 键但 updatedAt 更新的远端快照
	oldSnap, _ := json.Marshal(DomainSnapshot{
		Version:   SnapshotVersion,
		Domain:    DomainHighlights,
		UpdatedAt: 1_800_000_005,
		Items:     []json.RawMessage{json.RawMessage(`{"id":"h1","lessonEnid":"l1","text":"旧文本","note":"新笔记","updatedAt":1800000005}`)},
	})
	if _, err := tr.Put(ctx, DomainHighlights+".json", oldSnap, ""); err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(dir, d)
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Mode = ModeLocalFolder
	cfg.LocalFolderPath = shared
	cfg.Domains = DomainFlags{Highlights: true}
	res, err := eng.RunWithTransport(ctx, cfg, tr)
	if err != nil {
		t.Fatal(err)
	}
	hlRes := res.Domains[DomainHighlights]
	if hlRes.Pushed == 0 || hlRes.Skipped != 0 {
		t.Fatalf("expected Pushed>0 and Skipped==0 when remoteNeedsRewrite, got %+v", hlRes)
	}
}
