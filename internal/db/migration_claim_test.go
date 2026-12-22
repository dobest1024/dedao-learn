package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLegacyMigrationAndClaimAllTables(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "learn.db")

	// 1. 构造升级前的老库（无 owner 列、单列主键、无 is_pinned/custom_group、带 legacy MEMORY.md）
	rawSQL, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	legacyDDL := `
	CREATE TABLE products (
		enid TEXT PRIMARY KEY, category TEXT NOT NULL, kind TEXT NOT NULL DEFAULT 'course',
		alias_id TEXT NOT NULL DEFAULT '', class_id INTEGER NOT NULL DEFAULT 0,
		title TEXT NOT NULL, author TEXT NOT NULL DEFAULT '', intro TEXT NOT NULL DEFAULT '',
		cover_url TEXT NOT NULL DEFAULT '', total_count INTEGER NOT NULL DEFAULT 0,
		publish_count INTEGER NOT NULL DEFAULT 0, progress INTEGER NOT NULL DEFAULT 0,
		is_finished INTEGER NOT NULL DEFAULT 0, remote_group TEXT NOT NULL DEFAULT '',
		custom_group TEXT NOT NULL DEFAULT '', is_pinned INTEGER NOT NULL DEFAULT 0,
		in_library INTEGER NOT NULL DEFAULT 1, sort_order INTEGER NOT NULL DEFAULT 0,
		last_studied_at INTEGER NOT NULL DEFAULT 0, course_json TEXT NOT NULL DEFAULT '',
		course_synced_at INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE articles (
		kind TEXT NOT NULL, enid TEXT NOT NULL, product_enid TEXT NOT NULL DEFAULT '',
		chapter_id TEXT NOT NULL DEFAULT '', order_num INTEGER NOT NULL DEFAULT 0,
		seq INTEGER NOT NULL DEFAULT 0, title TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL DEFAULT '', publish_time INTEGER NOT NULL DEFAULT 0,
		duration INTEGER NOT NULL DEFAULT 0, has_video INTEGER NOT NULL DEFAULT 0,
		is_read INTEGER NOT NULL DEFAULT 0, is_free_try INTEGER NOT NULL DEFAULT 0,
		audio_alias_id TEXT NOT NULL DEFAULT '', local_audio_path TEXT NOT NULL DEFAULT '',
		listen_position REAL NOT NULL DEFAULT 0, blocks_json TEXT NOT NULL DEFAULT '',
		plain_text TEXT NOT NULL DEFAULT '', detail_json TEXT NOT NULL DEFAULT '',
		last_studied_at INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (kind, enid)
	);
	CREATE TABLE highlights (
		id TEXT PRIMARY KEY, product_enid TEXT NOT NULL DEFAULT '', product_title TEXT NOT NULL DEFAULT '',
		lesson_kind TEXT NOT NULL DEFAULT 'course', lesson_enid TEXT NOT NULL, lesson_title TEXT NOT NULL DEFAULT '',
		author TEXT NOT NULL DEFAULT '', block_index INTEGER NOT NULL DEFAULT 0,
		start_offset INTEGER NOT NULL DEFAULT 0, end_offset INTEGER NOT NULL DEFAULT 0,
		text TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', audio_time REAL NOT NULL DEFAULT -1,
		color TEXT NOT NULL DEFAULT 'amber', is_quote INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
	);
	CREATE TABLE action_items (
		id TEXT PRIMARY KEY, highlight_id TEXT NOT NULL DEFAULT '', product_enid TEXT NOT NULL DEFAULT '',
		product_title TEXT NOT NULL DEFAULT '', lesson_kind TEXT NOT NULL DEFAULT 'course',
		lesson_enid TEXT NOT NULL DEFAULT '', lesson_title TEXT NOT NULL DEFAULT '',
		text TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', due_date TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL, completed_at INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE review_cards (
		id TEXT PRIMARY KEY, source_type TEXT NOT NULL DEFAULT 'highlight', source_id TEXT UNIQUE,
		product_enid TEXT NOT NULL DEFAULT '', product_title TEXT NOT NULL DEFAULT '',
		lesson_kind TEXT NOT NULL DEFAULT 'course', lesson_enid TEXT NOT NULL DEFAULT '',
		lesson_title TEXT NOT NULL DEFAULT '', author TEXT NOT NULL DEFAULT '',
		block_index INTEGER NOT NULL DEFAULT 0, audio_time REAL NOT NULL DEFAULT -1,
		front TEXT NOT NULL DEFAULT '', back TEXT NOT NULL DEFAULT '',
		stability REAL NOT NULL DEFAULT 0, difficulty REAL NOT NULL DEFAULT 5,
		reps INTEGER NOT NULL DEFAULT 0, lapses INTEGER NOT NULL DEFAULT 0, state INTEGER NOT NULL DEFAULT 0,
		due_at INTEGER NOT NULL, last_review_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL
	);
	CREATE TABLE study_pulses (
		id INTEGER PRIMARY KEY AUTOINCREMENT, product_enid TEXT NOT NULL DEFAULT '',
		lesson_enid TEXT NOT NULL DEFAULT '', modality TEXT NOT NULL, seconds INTEGER NOT NULL,
		day_date TEXT NOT NULL, hour_of_day INTEGER NOT NULL, created_at INTEGER NOT NULL
	);
	CREATE INDEX idx_pulses_day ON study_pulses(day_date);
	CREATE TABLE study_topics (
		id TEXT PRIMARY KEY, title TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
		living_doc TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
	);
	CREATE TABLE study_topic_sources (
		id TEXT PRIMARY KEY, topic_id TEXT NOT NULL, source_kind TEXT NOT NULL,
		product_enid TEXT NOT NULL DEFAULT '', lesson_kind TEXT NOT NULL DEFAULT '',
		lesson_enid TEXT NOT NULL DEFAULT '', title TEXT NOT NULL, author TEXT NOT NULL DEFAULT '',
		snippet TEXT NOT NULL DEFAULT '', added_at INTEGER NOT NULL
	);
	CREATE TABLE mental_models (
		id TEXT PRIMARY KEY, name TEXT NOT NULL, category TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL DEFAULT '', boundaries TEXT NOT NULL DEFAULT '',
		pitfalls TEXT NOT NULL DEFAULT '', my_cases TEXT NOT NULL DEFAULT '',
		source_product_enid TEXT NOT NULL DEFAULT '', source_product_title TEXT NOT NULL DEFAULT '',
		source_lesson_kind TEXT NOT NULL DEFAULT '', source_lesson_enid TEXT NOT NULL DEFAULT '',
		source_lesson_title TEXT NOT NULL DEFAULT '', author TEXT NOT NULL DEFAULT '',
		use_count INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
	);
	CREATE TABLE ai_threads (
		id TEXT PRIMARY KEY, kind TEXT NOT NULL, target_key TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '', messages_json TEXT NOT NULL DEFAULT '[]',
		citations_json TEXT NOT NULL DEFAULT '[]', product_enids_json TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
	);
	CREATE TABLE activity_history (
		id TEXT PRIMARY KEY, kind TEXT NOT NULL DEFAULT '', title TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'queued', summary TEXT NOT NULL DEFAULT '',
		target_key TEXT NOT NULL DEFAULT '', product_enid TEXT NOT NULL DEFAULT '',
		lesson_kind TEXT NOT NULL DEFAULT '', lesson_enid TEXT NOT NULL DEFAULT '',
		asset_url TEXT NOT NULL DEFAULT '', size_bytes INTEGER NOT NULL DEFAULT 0,
		error_msg TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE doc_embeddings (
		doc_key TEXT PRIMARY KEY, doc_type TEXT NOT NULL, product_enid TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL, dim INTEGER NOT NULL, vec BLOB NOT NULL,
		text_hash TEXT NOT NULL, updated_at INTEGER NOT NULL
	);
	CREATE TABLE learning_account (id INTEGER PRIMARY KEY CHECK (id=1), scope TEXT NOT NULL);
	INSERT INTO learning_account VALUES (1, '');
	CREATE TABLE account_article_progress (
		owner TEXT NOT NULL, kind TEXT NOT NULL, enid TEXT NOT NULL,
		is_read INTEGER NOT NULL, listen_position REAL NOT NULL, last_studied_at INTEGER NOT NULL,
		PRIMARY KEY(owner,kind,enid)
	);
	CREATE TABLE account_product_progress (
		owner TEXT NOT NULL, enid TEXT NOT NULL, last_studied_at INTEGER NOT NULL, progress INTEGER NOT NULL,
		PRIMARY KEY(owner,enid)
	);

	INSERT INTO products(enid,category,title) VALUES('p1','bauhinia','老课程');
	INSERT INTO articles(kind,enid,product_enid,title) VALUES('course','l1','p1','第一讲');
	INSERT INTO highlights(id,lesson_enid,text,note,created_at,updated_at) VALUES('hl_dup','l1','老旧划线','旧备注',100,100);
	INSERT INTO highlights(id,lesson_enid,text,note,created_at,updated_at) VALUES('hl_only_old','l1','仅旧库有','',100,120);
	INSERT INTO action_items(id,text,created_at) VALUES('act_1','老行动',100);
	INSERT INTO review_cards(id,source_id,front,back,reps,last_review_at,due_at,created_at) VALUES('rc_old','hl:shared','旧卡','reps多',5,500,600,100);
	INSERT INTO review_cards(id,source_id,front,back,reps,last_review_at,due_at,created_at) VALUES('rc_lose','hl:lose','旧卡输','reps少',1,200,300,100);
	INSERT INTO study_pulses(product_enid,lesson_enid,modality,seconds,day_date,hour_of_day,created_at) VALUES('p1','l1','read',120,'2026-12-01',9,100);
	INSERT INTO study_topics(id,title,created_at,updated_at) VALUES('tp_1','老专题',100,100);
	INSERT INTO study_topic_sources(id,topic_id,source_kind,title,added_at) VALUES('ts_1','tp_1','note','老资料',100);
	INSERT INTO mental_models(id,name,created_at,updated_at) VALUES('mm_1','老模型',100,100);
	INSERT INTO ai_threads(id,kind,target_key,title,created_at,updated_at) VALUES('th_1','brain','library','老对话',100,100);
	INSERT INTO activity_history(id,title,status,created_at,updated_at) VALUES('ah_1','老任务','done',100,100);
	INSERT INTO doc_embeddings(doc_key,doc_type,model,dim,vec,text_hash,updated_at) VALUES('highlight:hl_only_old','highlight','m1',1,X'0000803F','h1',100);
	INSERT INTO doc_embeddings(doc_key,doc_type,model,dim,vec,text_hash,updated_at) VALUES('article:course:l1','article','m1',1,X'0000803F','h2',100);
	INSERT INTO account_article_progress VALUES('','course','l1',1,45.0,100);
	INSERT INTO account_product_progress VALUES('','p1',100,40);
	`
	if _, err := rawSQL.Exec(legacyDDL); err != nil {
		t.Fatal(err)
	}
	rawSQL.Close()

	legacyMem := filepath.Join(dir, "MEMORY.md")
	if err := os.WriteFile(legacyMem, []byte("旧版阅读记忆"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. 通过 Open() 执行迁移（应幂等且升级为复合主键）
	d, err := Open(dir)
	if err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	defer d.Close()

	// 未登录（scope=''）：hasLegacy=true, canClaim=false
	sum, err := d.LegacyUnscopedSummary(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !sum.HasLegacy || sum.CanClaim {
		t.Fatalf("expected hasLegacy=true canClaim=false when unscoped, got %+v", sum)
	}
	if _, err := d.ClaimLegacyData(dir, filepath.Join(dir, "backups")); err == nil {
		t.Fatal("expected ClaimLegacyData error when unscoped")
	}
	if sum.Counts.Highlights != 2 || sum.Counts.ReviewCards != 2 || sum.Counts.Topics != 1 ||
		sum.Counts.MentalModels != 1 || sum.Counts.AIThreads != 1 || sum.Counts.Activities != 1 ||
		sum.Counts.ArticleProgress != 1 || sum.Counts.ProductProgress != 1 || sum.Counts.HasMemory {
		t.Fatalf("unexpected legacy counts: %+v", sum.Counts)
	}

	// 切到 uid:__authed__ 仍不可认领，且此时检测到旧 MEMORY.md
	if _, err := d.sql.Exec(`UPDATE learning_account SET scope='uid:__authed__'`); err != nil {
		t.Fatal(err)
	}
	if s2, _ := d.LegacyUnscopedSummary(dir); s2.CanClaim || !s2.Counts.HasMemory {
		t.Fatalf("uid:__authed__ must not be claimable and should detect legacy memory: %+v", s2)
	}

	// 3. 登录有效账号 uid:acc_a，并预先构造冲突行
	if err := d.ActivateLibrary("acc_a"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`INSERT INTO highlights(owner,id,lesson_enid,text,note,created_at,updated_at) VALUES('uid:acc_a','hl_dup','l1','新账号划线','更新的笔记',200,200)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`INSERT INTO review_cards(owner,id,source_id,front,back,reps,last_review_at,due_at,created_at) VALUES('uid:acc_a','rc_new_same_src','hl:shared','新卡但reps少','输',1,100,200,100)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`INSERT INTO review_cards(owner,id,source_id,front,back,reps,last_review_at,due_at,created_at) VALUES('uid:acc_a','rc_win','hl:lose','新卡reps多','赢',8,900,1000,100)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`INSERT INTO account_article_progress(owner,kind,enid,is_read,listen_position,last_studied_at) VALUES('uid:acc_a','course','l1',0,88.0,250)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`UPDATE articles SET is_read=0, listen_position=88.0, last_studied_at=250 WHERE kind='course' AND enid='l1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.Exec(`UPDATE products SET progress=20, last_studied_at=250, is_pinned=1, custom_group='重点' WHERE enid='p1'`); err != nil {
		t.Fatal(err)
	}

	// 4. 执行安全认领
	backupDir := filepath.Join(dir, "backups")
	res, err := d.ClaimLegacyData(dir, backupDir)
	if err != nil {
		t.Fatalf("ClaimLegacyData failed: %v", err)
	}
	if !res.Claimed.MemoryClaimed {
		t.Fatalf("expected memoryClaimed=true, got %+v", res.Claimed)
	}
	info, err := os.Stat(res.BackupPath)
	if err != nil {
		t.Fatalf("backup file missing: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("backup perm want 0600, got %o", info.Mode().Perm())
	}

	// 验证冲突解决：hl_dup 保留更新的 uid:acc_a；rc_old（reps=5）胜过 rc_new_same_src（reps=1）；rc_win（reps=8）胜过 rc_lose（reps=1）
	hlDup, err := d.GetHighlight("hl_dup")
	if err != nil || hlDup.Note != "更新的笔记" {
		t.Fatalf("expected newer highlight kept, got %+v err=%v", hlDup, err)
	}
	if _, err := d.GetHighlight("hl_only_old"); err != nil {
		t.Fatalf("expected hl_only_old claimed: %v", err)
	}
	if c, err := d.GetReviewCard("rc_old"); err != nil || c.Reps != 5 {
		t.Fatalf("expected rc_old to win source_id collision, got %+v err=%v", c, err)
	}
	if c, err := d.GetReviewCard("rc_win"); err != nil || c.Reps != 8 {
		t.Fatalf("expected rc_win to win source_id collision, got %+v err=%v", c, err)
	}

	// 验证进度合并：is_read 取 MAX (1)，listen_position 保留已有 last_studied_at>0 的断点 (88.0)，product progress 取 MAX (40)，is_pinned=1，custom_group='重点'
	var isRead int
	var pos float64
	var lastAt int64
	if err := d.sql.QueryRow(`SELECT is_read, listen_position, last_studied_at FROM articles WHERE kind='course' AND enid='l1'`).Scan(&isRead, &pos, &lastAt); err != nil {
		t.Fatal(err)
	}
	if isRead != 1 || pos != 88.0 || lastAt != 250 {
		t.Fatalf("article progress merge wrong: read=%d pos=%f lastAt=%d", isRead, pos, lastAt)
	}
	p1, err := d.GetProduct("p1")
	if err != nil || p1.Progress != 40 || p1.LastStudiedAt != 250 || !p1.Pinned || p1.CustomGroup != "重点" {
		t.Fatalf("product merge wrong: %+v err=%v", p1, err)
	}

	// 验证 doc_embeddings：个人文档归 uid:acc_a，共享文档保持 ''
	var hlEmbOwner, artEmbOwner string
	_ = d.sql.QueryRow(`SELECT owner FROM doc_embeddings WHERE doc_key='highlight:hl_only_old'`).Scan(&hlEmbOwner)
	_ = d.sql.QueryRow(`SELECT owner FROM doc_embeddings WHERE doc_key='article:course:l1'`).Scan(&artEmbOwner)
	if hlEmbOwner != "uid:acc_a" || artEmbOwner != "" {
		t.Fatalf("embedding owners wrong: hl=%q art=%q", hlEmbOwner, artEmbOwner)
	}

	// 验证 MEMORY.md 分片复制权限为 0600，且再次检测无待认领数据
	scopedMem := memoryPathForScope(dir, "uid:acc_a")
	mInfo, err := os.Stat(scopedMem)
	if err != nil {
		t.Fatalf("scoped memory missing: %v", err)
	}
	if runtime.GOOS != "windows" && mInfo.Mode().Perm() != 0o600 {
		t.Fatalf("scoped memory perm want 0600, got %o", mInfo.Mode().Perm())
	}
	after, err := d.LegacyUnscopedSummary(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after.HasLegacy || after.CanClaim {
		t.Fatalf("expected no legacy data after claim, got %+v", after)
	}
}

func TestFullAccountIsolationSearchTagsAndPinned(t *testing.T) {
	d := openTestDB(t)
	now := time.Unix(1_800_000_000, 0)
	d.SetClock(func() time.Time { return now })

	if err := d.UpsertProduct(Product{Enid: "p_shared", Category: "bauhinia", Kind: "course", Title: "共享课程"}); err != nil {
		t.Fatal(err)
	}

	// 账号 A 创建全部个人数据 + 置顶/分组 + 130 条含「系统思考」的划线（验证 FTS5 LIMIT 不饿死账号 B）
	if err := d.ActivateLibrary("acct_a"); err != nil {
		t.Fatal(err)
	}
	grpA := "A组"
	pinA := true
	if _, err := d.PatchProduct("p_shared", &grpA, &pinA); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateHighlight(Highlight{LessonEnid: "l1", Text: "A账号专属标签摘录", Tags: []string{"长期主义", "复利"}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 130; i++ {
		if _, err := d.CreateHighlight(Highlight{LessonEnid: "l_spam", Text: "系统思考账号A填充内容"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.CreateStudyTopic("A专题", "A描述"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateMentalModel(MentalModel{Name: "A模型", Summary: "A摘要"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SaveAIThread(AIThread{Kind: "brain", TargetKey: "library", Title: "A对话", Messages: []AIThreadMessage{{Role: "user", Content: "系统思考是什么"}}}); err != nil {
		t.Fatal(err)
	}
	if err := d.UpsertActivity(ActivityRecord{ID: "act_same", Kind: "video", Title: "A任务", Status: "done"}); err != nil {
		t.Fatal(err)
	}

	// 标签过滤与 Markdown 导出含标签
	byTag, total, err := d.ListHighlights(HighlightFilter{Tag: "长期主义"})
	if err != nil || total != 1 || len(byTag) != 1 {
		t.Fatalf("tag filter failed: total=%d len=%d err=%v", total, len(byTag), err)
	}
	_, md, err := d.ExportMarkdown("")
	if err != nil || !strings.Contains(md, "#长期主义") {
		t.Fatalf("ExportMarkdown missing tag: err=%v md=%s", err, md)
	}

	// 切换到账号 B：所有个人表完全隔离，products 置顶与分组重置，同 id activity 不冲突
	if err := d.ActivateLibrary("acct_b"); err != nil {
		t.Fatal(err)
	}
	pb, _ := d.GetProduct("p_shared")
	if pb.Pinned || pb.CustomGroup != "" {
		t.Fatalf("product pinned/customGroup leaked to B: %+v", pb)
	}
	if tops, _ := d.ListStudyTopics(); len(tops) != 0 {
		t.Fatalf("topics leaked to B: %+v", tops)
	}
	if mods, _ := d.ListMentalModels("", ""); len(mods) != 0 {
		t.Fatalf("models leaked to B: %+v", mods)
	}
	if ths, _ := d.ListAIThreads("", "", 50); len(ths) != 0 {
		t.Fatalf("ai_threads leaked to B: %+v", ths)
	}
	if acts, _ := d.ListActivities(50); len(acts) != 0 {
		t.Fatalf("activities leaked to B: %+v", acts)
	}
	if err := d.UpsertActivity(ActivityRecord{ID: "act_same", Kind: "video", Title: "B任务", Status: "done"}); err != nil {
		t.Fatalf("same activity id across accounts should succeed: %v", err)
	}
	if _, err := d.CreateHighlight(Highlight{LessonEnid: "l_b", Text: "系统思考账号B唯一命中"}); err != nil {
		t.Fatal(err)
	}

	// Search 不会因 A 的 130 条匹配饿死 B
	sr, err := d.Search("系统思考")
	if err != nil {
		t.Fatal(err)
	}
	if len(sr.Highlights) != 1 || !strings.Contains(sr.Highlights[0].Text, "账号B唯一命中") {
		t.Fatalf("Search starved or leaked across accounts: %+v", sr.Highlights)
	}
	if len(sr.AiThreads) != 0 {
		t.Fatalf("account A thread leaked into B search: %+v", sr.AiThreads)
	}

	// 切回账号 A：置顶/分组与任务均完整恢复
	if err := d.ActivateLibrary("acct_a"); err != nil {
		t.Fatal(err)
	}
	pa, _ := d.GetProduct("p_shared")
	if !pa.Pinned || pa.CustomGroup != "A组" {
		t.Fatalf("account A pinned/customGroup not restored: %+v", pa)
	}
	actsA, _ := d.ListActivities(50)
	if len(actsA) != 1 || actsA[0].Title != "A任务" {
		t.Fatalf("account A activity corrupted: %+v", actsA)
	}
}
