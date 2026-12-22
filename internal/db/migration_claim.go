package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LegacyCounts 统计尚未归属到具体账号（owner=''）的历史个人数据条数。
type LegacyCounts struct {
	Highlights      int  `json:"highlights"`
	ReviewCards     int  `json:"reviewCards"`
	ActionItems     int  `json:"actionItems"`
	StudyPulses     int  `json:"studyPulses"`
	Topics          int  `json:"topics"`
	MentalModels    int  `json:"mentalModels"`
	AIThreads       int  `json:"aiThreads"`
	Activities      int  `json:"activities"`
	ArticleProgress int  `json:"articleProgress"`
	ProductProgress int  `json:"productProgress"`
	HasMemory       bool `json:"hasMemory"`
}

// Total 返回所有待认领的数据库行总数（不含 MEMORY.md）。
func (c LegacyCounts) Total() int {
	return c.Highlights + c.ReviewCards + c.ActionItems + c.StudyPulses +
		c.Topics + c.MentalModels + c.AIThreads + c.Activities +
		c.ArticleProgress + c.ProductProgress
}

// LegacySummary GET /api/account/legacy-data 响应结构。
type LegacySummary struct {
	HasLegacy bool         `json:"hasLegacy"`
	CanClaim  bool         `json:"canClaim"`
	Counts    LegacyCounts `json:"counts"`
}

// LegacyClaimCounts 实际认领（含冲突合并）的数据条数。
type LegacyClaimCounts struct {
	Highlights      int  `json:"highlights"`
	ReviewCards     int  `json:"reviewCards"`
	ActionItems     int  `json:"actionItems"`
	StudyPulses     int  `json:"studyPulses"`
	Topics          int  `json:"topics"`
	MentalModels    int  `json:"mentalModels"`
	AIThreads       int  `json:"aiThreads"`
	Activities      int  `json:"activities"`
	ArticleProgress int  `json:"articleProgress"`
	ProductProgress int  `json:"productProgress"`
	MemoryClaimed   bool `json:"memoryClaimed"`
}

// LegacyClaimResult POST /api/account/claim-legacy 响应结构。
type LegacyClaimResult struct {
	BackupPath string            `json:"backupPath"`
	Claimed    LegacyClaimCounts `json:"claimed"`
}

// IsValidClaimScope 判断 learning_account.scope 是否为有效的已登录用户作用域（uid:<非空且非 __authed__>）。
func IsValidClaimScope(scope string) bool {
	return strings.HasPrefix(scope, "uid:") && len(scope) > 4 && scope != "uid:__authed__"
}

// memoryPathForScope 与 internal/ai.MemoryPathForScope 保持一致，避免 db -> ai 循环依赖。
func memoryPathForScope(dataDir, scope string) string {
	base := strings.TrimSpace(dataDir)
	if scope == "" {
		return filepath.Join(base, "MEMORY.md")
	}
	sum := sha256.Sum256([]byte(scope))
	return filepath.Join(base, "memory", "MEMORY-"+hex.EncodeToString(sum[:])[:16]+".md")
}

func fileExistsNonDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// LegacyUnscopedSummary 打开 dataDir/learn.db 并统计历史未归属数据。
func LegacyUnscopedSummary(dataDir string) (LegacySummary, error) {
	d, err := Open(dataDir)
	if err != nil {
		return LegacySummary{}, err
	}
	defer d.Close()
	return d.LegacyUnscopedSummary(dataDir)
}

// LegacyUnscopedSummary 统计当前数据库中尚未归属账号（owner=''）的历史数据。
func (d *DB) LegacyUnscopedSummary(dataDir string) (LegacySummary, error) {
	scope, err := d.LearningScope()
	if err != nil {
		return LegacySummary{}, err
	}
	var c LegacyCounts
	countOwnerEmpty := func(table string) (int, error) {
		var n int
		err := d.sql.QueryRow(`SELECT COUNT(1) FROM ` + table + ` WHERE owner=''`).Scan(&n)
		return n, err
	}
	if c.Highlights, err = countOwnerEmpty("highlights"); err != nil {
		return LegacySummary{}, err
	}
	if c.ReviewCards, err = countOwnerEmpty("review_cards"); err != nil {
		return LegacySummary{}, err
	}
	if c.ActionItems, err = countOwnerEmpty("action_items"); err != nil {
		return LegacySummary{}, err
	}
	if c.StudyPulses, err = countOwnerEmpty("study_pulses"); err != nil {
		return LegacySummary{}, err
	}
	if c.Topics, err = countOwnerEmpty("study_topics"); err != nil {
		return LegacySummary{}, err
	}
	if c.MentalModels, err = countOwnerEmpty("mental_models"); err != nil {
		return LegacySummary{}, err
	}
	if c.AIThreads, err = countOwnerEmpty("ai_threads"); err != nil {
		return LegacySummary{}, err
	}
	if c.Activities, err = countOwnerEmpty("activity_history"); err != nil {
		return LegacySummary{}, err
	}
	if c.ArticleProgress, err = countOwnerEmpty("account_article_progress"); err != nil {
		return LegacySummary{}, err
	}
	if c.ProductProgress, err = countOwnerEmpty("account_product_progress"); err != nil {
		return LegacySummary{}, err
	}
	if strings.TrimSpace(dataDir) != "" && scope != "" {
		legacyMem := memoryPathForScope(dataDir, "")
		scopedMem := memoryPathForScope(dataDir, scope)
		if fileExistsNonDir(legacyMem) && !fileExistsNonDir(scopedMem) {
			c.HasMemory = true
		}
	}
	hasLegacy := c.Total() > 0 || c.HasMemory
	return LegacySummary{
		HasLegacy: hasLegacy,
		CanClaim:  hasLegacy && IsValidClaimScope(scope),
		Counts:    c,
	}, nil
}

// ClaimLegacyData 打开 dataDir/learn.db，备份至 backupDir（0600），并将历史未归属数据安全认领到当前登录账号。
func ClaimLegacyData(dataDir, backupDir string) (LegacyClaimResult, error) {
	d, err := Open(dataDir)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	defer d.Close()
	return d.ClaimLegacyData(dataDir, backupDir)
}

// ClaimLegacyData 将 owner='' 的历史数据安全迁移/合并到当前已登录账号（uid:...）。
// 迁移前通过 VACUUM INTO 创建 0600 权限的时间戳备份；所有表修改在单个 BEGIN IMMEDIATE 事务中完成。
func (d *DB) ClaimLegacyData(dataDir, backupDir string) (LegacyClaimResult, error) {
	scope, err := d.LearningScope()
	if err != nil {
		return LegacyClaimResult{}, err
	}
	if !IsValidClaimScope(scope) {
		return LegacyClaimResult{}, fmt.Errorf("%w: 请先登录有效账号后再认领历史数据", ErrInvalidInput)
	}
	if strings.TrimSpace(backupDir) == "" {
		backupDir = filepath.Join(strings.TrimSpace(dataDir), "backups")
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return LegacyClaimResult{}, fmt.Errorf("创建备份目录失败: %w", err)
	}
	var rnd [4]byte
	_, _ = rand.Read(rnd[:])
	backupName := fmt.Sprintf("learn-before-claim-%s-%s.db", d.now().Format("20060102-150405"), hex.EncodeToString(rnd[:]))
	backupPath := filepath.Join(backupDir, backupName)
	quotedBackup := strings.ReplaceAll(backupPath, "'", "''")
	if _, err := d.sql.Exec(`VACUUM INTO '` + quotedBackup + `'`); err != nil {
		return LegacyClaimResult{}, fmt.Errorf("备份数据库失败: %w", err)
	}
	if err := os.Chmod(backupPath, 0o600); err != nil {
		return LegacyClaimResult{}, fmt.Errorf("设置备份权限失败: %w", err)
	}

	ctx := context.Background()
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return LegacyClaimResult{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()

	// 再次在写锁内验证作用域未被并发切换
	var txScope string
	if err := conn.QueryRowContext(ctx, `SELECT scope FROM learning_account`).Scan(&txScope); err != nil {
		return LegacyClaimResult{}, err
	}
	if txScope != scope || !IsValidClaimScope(txScope) {
		return LegacyClaimResult{}, fmt.Errorf("%w: 账号状态已变更，请重试", ErrInvalidInput)
	}

	var claimed LegacyClaimCounts

	// 1. 普通 (owner, id) 复合主键表：若目标账号已存在同 id 记录，保留较新/更丰富的那条，并删除旧 owner='' 行。
	claimed.Highlights, err = claimIDTableByTime(ctx, conn, "highlights", scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	claimed.ActionItems, err = claimIDTableByTime(ctx, conn, "action_items", scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	claimed.Topics, err = claimIDTableByTime(ctx, conn, "study_topics", scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	if _, err = claimIDTableByTime(ctx, conn, "study_topic_sources", scope); err != nil {
		return LegacyClaimResult{}, err
	}
	claimed.MentalModels, err = claimIDTableByTime(ctx, conn, "mental_models", scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	claimed.AIThreads, err = claimIDTableByTime(ctx, conn, "ai_threads", scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	claimed.Activities, err = claimIDTableByTime(ctx, conn, "activity_history", scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}

	// 2. review_cards：同时处理 (owner, id) 冲突和 UNIQUE(owner, source_id) 冲突，绝不中止。
	claimed.ReviewCards, err = claimReviewCards(ctx, conn, scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}

	// 3. study_pulses：无业务 id 冲突，直接变更 owner。
	res, err := conn.ExecContext(ctx, `UPDATE study_pulses SET owner=? WHERE owner=''`, scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		claimed.StudyPulses = int(n)
	}

	// 4. account_article_progress：合并 MAX(is_read)、保留已有 listen_position（last_studied_at>0 时）、MAX(last_studied_at) 并同步 live articles。
	claimed.ArticleProgress, err = claimArticleProgress(ctx, conn, scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}

	// 5. account_product_progress：合并 MAX(progress)、MAX(last_studied_at)、MAX(is_pinned)、非空 custom_group 并同步 live products。
	claimed.ProductProgress, err = claimProductProgress(ctx, conn, scope)
	if err != nil {
		return LegacyClaimResult{}, err
	}

	// 6. doc_embeddings：仅迁移个人向量（highlight / mental_model），共享文档保持 owner=''。
	if err = claimPersonalEmbeddings(ctx, conn, scope); err != nil {
		return LegacyClaimResult{}, err
	}

	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return LegacyClaimResult{}, err
	}
	committed = true

	// 7. MEMORY.md：若旧根级文件存在且当前账号尚未拥有独立文件，则以 0600 权限复制。
	if strings.TrimSpace(dataDir) != "" {
		legacyMem := memoryPathForScope(dataDir, "")
		scopedMem := memoryPathForScope(dataDir, scope)
		if fileExistsNonDir(legacyMem) && !fileExistsNonDir(scopedMem) {
			if raw, err := os.ReadFile(legacyMem); err == nil {
				if mkErr := os.MkdirAll(filepath.Dir(scopedMem), 0o700); mkErr == nil {
					if wErr := os.WriteFile(scopedMem, raw, 0o600); wErr == nil {
						claimed.MemoryClaimed = true
					}
				}
			}
		}
	}

	return LegacyClaimResult{
		BackupPath: backupPath,
		Claimed:    claimed,
	}, nil
}

func claimIDTableByTime(ctx context.Context, conn *sql.Conn, table, scope string) (int, error) {
	// 查询所有冲突 id
	conflictQuery := fmt.Sprintf(`SELECT o.id FROM %s o WHERE o.owner='' AND EXISTS (SELECT 1 FROM %s n WHERE n.owner=? AND n.id=o.id)`, table, table)
	cRows, err := conn.QueryContext(ctx, conflictQuery, scope)
	if err != nil {
		return 0, err
	}
	var conflictIDs []string
	for cRows.Next() {
		var id string
		if err := cRows.Scan(&id); err != nil {
			cRows.Close()
			return 0, err
		}
		conflictIDs = append(conflictIDs, id)
	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		return 0, err
	}

	// 决定冲突行保留哪一条：比较两个owner各自的时间戳和内容长度
	resolved := 0
	for _, id := range conflictIDs {
		oldWins, err := compareConflictRow(ctx, conn, table, id, scope)
		if err != nil {
			return 0, err
		}
		if oldWins {
			if _, err := conn.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE owner=? AND id=?`, table), scope, id); err != nil {
				return 0, err
			}
			if _, err := conn.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET owner=? WHERE owner='' AND id=?`, table), scope, id); err != nil {
				return 0, err
			}
		} else {
			if _, err := conn.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE owner='' AND id=?`, table), id); err != nil {
				return 0, err
			}
		}
		resolved++
	}

	// 无冲突行直接变更 owner
	res, err := conn.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET owner=? WHERE owner=''`, table), scope)
	if err != nil {
		return 0, err
	}
	moved, _ := res.RowsAffected()
	return resolved + int(moved), nil
}

func compareConflictRow(ctx context.Context, conn *sql.Conn, table, id, scope string) (oldWins bool, err error) {
	var scoreSQL string
	switch table {
	case "highlights":
		scoreSQL = `SELECT updated_at, LENGTH(note) + LENGTH(text) FROM highlights WHERE owner=? AND id=?`
	case "action_items":
		scoreSQL = `SELECT MAX(created_at, completed_at), CASE WHEN status='done' THEN 1000 ELSE 0 END + LENGTH(text) FROM action_items WHERE owner=? AND id=?`
	case "study_topics":
		scoreSQL = `SELECT updated_at, LENGTH(living_doc) + LENGTH(description) FROM study_topics WHERE owner=? AND id=?`
	case "study_topic_sources":
		scoreSQL = `SELECT added_at, LENGTH(snippet) FROM study_topic_sources WHERE owner=? AND id=?`
	case "mental_models":
		scoreSQL = `SELECT updated_at, use_count*1000 + LENGTH(my_cases) + LENGTH(summary) FROM mental_models WHERE owner=? AND id=?`
	case "ai_threads":
		scoreSQL = `SELECT updated_at, LENGTH(messages_json) FROM ai_threads WHERE owner=? AND id=?`
	case "activity_history":
		scoreSQL = `SELECT updated_at, created_at FROM activity_history WHERE owner=? AND id=?`
	default:
		return false, nil
	}
	var oldTS, oldRich, newTS, newRich int64
	if err := conn.QueryRowContext(ctx, scoreSQL, "", id).Scan(&oldTS, &oldRich); err != nil {
		return false, err
	}
	if err := conn.QueryRowContext(ctx, scoreSQL, scope, id).Scan(&newTS, &newRich); err != nil {
		return false, err
	}
	if oldTS != newTS {
		return oldTS > newTS, nil
	}
	return oldRich > newRich, nil
}

func claimReviewCards(ctx context.Context, conn *sql.Conn, scope string) (int, error) {
	// 读取所有 owner='' 的旧卡片
	rows, err := conn.QueryContext(ctx, `SELECT id, source_id, reps, last_review_at, created_at FROM review_cards WHERE owner=''`)
	if err != nil {
		return 0, err
	}
	type rcMeta struct {
		id           string
		sourceID     sql.NullString
		reps         int
		lastReviewAt int64
		createdAt    int64
	}
	var legacy []rcMeta
	for rows.Next() {
		var m rcMeta
		if err := rows.Scan(&m.id, &m.sourceID, &m.reps, &m.lastReviewAt, &m.createdAt); err != nil {
			rows.Close()
			return 0, err
		}
		legacy = append(legacy, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	better := func(aReps int, aLast, aCreated int64, bReps int, bLast, bCreated int64) bool {
		if aReps != bReps {
			return aReps > bReps
		}
		if aLast != bLast {
			return aLast > bLast
		}
		return aCreated > bCreated
	}

	count := 0
	for _, m := range legacy {
		// 先检查同 owner+id 冲突
		var exReps int
		var exLast, exCreated int64
		err := conn.QueryRowContext(ctx, `SELECT reps, last_review_at, created_at FROM review_cards WHERE owner=? AND id=?`, scope, m.id).
			Scan(&exReps, &exLast, &exCreated)
		if err == nil {
			if better(m.reps, m.lastReviewAt, m.createdAt, exReps, exLast, exCreated) {
				if _, err := conn.ExecContext(ctx, `DELETE FROM review_cards WHERE owner=? AND id=?`, scope, m.id); err != nil {
					return 0, err
				}
			} else {
				if _, err := conn.ExecContext(ctx, `DELETE FROM review_cards WHERE owner='' AND id=?`, m.id); err != nil {
					return 0, err
				}
				count++
				continue
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}

		// 再检查同 owner+source_id 冲突
		if m.sourceID.Valid && strings.TrimSpace(m.sourceID.String) != "" {
			var srcConflictID string
			err := conn.QueryRowContext(ctx, `SELECT id, reps, last_review_at, created_at FROM review_cards WHERE owner=? AND source_id=?`, scope, m.sourceID.String).
				Scan(&srcConflictID, &exReps, &exLast, &exCreated)
			if err == nil {
				if better(m.reps, m.lastReviewAt, m.createdAt, exReps, exLast, exCreated) {
					if _, err := conn.ExecContext(ctx, `DELETE FROM review_cards WHERE owner=? AND id=?`, scope, srcConflictID); err != nil {
						return 0, err
					}
				} else {
					if _, err := conn.ExecContext(ctx, `DELETE FROM review_cards WHERE owner='' AND id=?`, m.id); err != nil {
						return 0, err
					}
					count++
					continue
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
		}

		if _, err := conn.ExecContext(ctx, `UPDATE review_cards SET owner=? WHERE owner='' AND id=?`, scope, m.id); err != nil {
			return 0, err
		}
		count++
	}
	return count, nil
}

func claimArticleProgress(ctx context.Context, conn *sql.Conn, scope string) (int, error) {
	rows, err := conn.QueryContext(ctx, `SELECT kind, enid, is_read, listen_position, last_studied_at FROM account_article_progress WHERE owner=''`)
	if err != nil {
		return 0, err
	}
	type apRow struct {
		kind, enid     string
		isRead         int
		listenPosition float64
		lastStudiedAt  int64
	}
	var legacy []apRow
	for rows.Next() {
		var r apRow
		if err := rows.Scan(&r.kind, &r.enid, &r.isRead, &r.listenPosition, &r.lastStudiedAt); err != nil {
			rows.Close()
			return 0, err
		}
		legacy = append(legacy, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, r := range legacy {
		_, err := conn.ExecContext(ctx, `INSERT INTO account_article_progress(owner, kind, enid, is_read, listen_position, last_studied_at)
VALUES(?,?,?,?,?,?)
ON CONFLICT(owner, kind, enid) DO UPDATE SET
 is_read=MAX(account_article_progress.is_read, excluded.is_read),
 listen_position=CASE WHEN account_article_progress.last_studied_at>0 THEN account_article_progress.listen_position ELSE excluded.listen_position END,
 last_studied_at=MAX(account_article_progress.last_studied_at, excluded.last_studied_at)`,
			scope, r.kind, r.enid, r.isRead, r.listenPosition, r.lastStudiedAt)
		if err != nil {
			return 0, err
		}
		// 同步应用到当前 live articles 投影
		if _, err := conn.ExecContext(ctx, `UPDATE articles SET
 is_read=MAX(is_read, ?),
 listen_position=CASE WHEN last_studied_at>0 THEN listen_position ELSE ? END,
 last_studied_at=MAX(last_studied_at, ?)
WHERE kind=? AND enid=?`, r.isRead, r.listenPosition, r.lastStudiedAt, r.kind, r.enid); err != nil {
			return 0, err
		}
	}
	if len(legacy) > 0 {
		if _, err := conn.ExecContext(ctx, `DELETE FROM account_article_progress WHERE owner=''`); err != nil {
			return 0, err
		}
	}
	return len(legacy), nil
}

func claimProductProgress(ctx context.Context, conn *sql.Conn, scope string) (int, error) {
	rows, err := conn.QueryContext(ctx, `SELECT enid, last_studied_at, progress, is_pinned, custom_group FROM account_product_progress WHERE owner=''`)
	if err != nil {
		return 0, err
	}
	type ppRow struct {
		enid          string
		lastStudiedAt int64
		progress      int
		isPinned      int
		customGroup   string
	}
	var legacy []ppRow
	for rows.Next() {
		var r ppRow
		if err := rows.Scan(&r.enid, &r.lastStudiedAt, &r.progress, &r.isPinned, &r.customGroup); err != nil {
			rows.Close()
			return 0, err
		}
		legacy = append(legacy, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, r := range legacy {
		_, err := conn.ExecContext(ctx, `INSERT INTO account_product_progress(owner, enid, last_studied_at, progress, is_pinned, custom_group)
VALUES(?,?,?,?,?,?)
ON CONFLICT(owner, enid) DO UPDATE SET
 progress=MAX(account_product_progress.progress, excluded.progress),
 last_studied_at=MAX(account_product_progress.last_studied_at, excluded.last_studied_at),
 is_pinned=MAX(account_product_progress.is_pinned, excluded.is_pinned),
 custom_group=CASE WHEN account_product_progress.custom_group<>'' THEN account_product_progress.custom_group ELSE excluded.custom_group END`,
			scope, r.enid, r.lastStudiedAt, r.progress, r.isPinned, r.customGroup)
		if err != nil {
			return 0, err
		}
		// 同步应用到当前 live products 投影
		if _, err := conn.ExecContext(ctx, `UPDATE products SET
 progress=MAX(progress, ?),
 last_studied_at=MAX(last_studied_at, ?),
 is_pinned=MAX(is_pinned, ?),
 custom_group=CASE WHEN custom_group<>'' THEN custom_group ELSE ? END
WHERE enid=?`, r.progress, r.lastStudiedAt, r.isPinned, r.customGroup, r.enid); err != nil {
			return 0, err
		}
	}
	if len(legacy) > 0 {
		if _, err := conn.ExecContext(ctx, `DELETE FROM account_product_progress WHERE owner=''`); err != nil {
			return 0, err
		}
	}
	return len(legacy), nil
}

func claimPersonalEmbeddings(ctx context.Context, conn *sql.Conn, scope string) error {
	// 若同 doc_key 已存在，保留 updated_at 较新者
	if _, err := conn.ExecContext(ctx, `DELETE FROM doc_embeddings
WHERE owner='' AND doc_type IN ('highlight','mental_model')
  AND EXISTS (
    SELECT 1 FROM doc_embeddings n
    WHERE n.owner=? AND n.doc_key=doc_embeddings.doc_key AND n.updated_at>=doc_embeddings.updated_at
  )`, scope); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM doc_embeddings
WHERE owner=? AND doc_type IN ('highlight','mental_model')
  AND EXISTS (
    SELECT 1 FROM doc_embeddings o
    WHERE o.owner='' AND o.doc_key=doc_embeddings.doc_key AND o.updated_at>doc_embeddings.updated_at
  )`, scope); err != nil {
		return err
	}
	_, err := conn.ExecContext(ctx, `UPDATE doc_embeddings SET owner=? WHERE owner='' AND doc_type IN ('highlight','mental_model')`, scope)
	return err
}
