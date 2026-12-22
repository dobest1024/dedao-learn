package db

import (
	"database/sql"
	"errors"
	"strings"
)

// Product 已购内容（课程 / 听书 / 电子书），字段与 CONTRACT §4 一致。
type Product struct {
	Enid          string `json:"enid"`
	Category      string `json:"category"`
	Title         string `json:"title"`
	Author        string `json:"author"`
	Intro         string `json:"intro"`
	Cover         string `json:"cover"`
	Progress      int    `json:"progress"`
	TotalCount    int    `json:"totalCount"`
	PublishCount  int    `json:"publishCount"`
	IsFinished    bool   `json:"isFinished"`
	RemoteGroup   string `json:"remoteGroup"`
	CustomGroup   string `json:"customGroup"`
	Pinned        bool   `json:"pinned"`
	InLibrary     bool   `json:"inLibrary"`
	LastStudiedAt int64  `json:"lastStudiedAt"`
	Kind          string `json:"kind"`
	AliasID       string `json:"aliasId,omitempty"`
	ClassID       int64  `json:"-"`
}

const productCols = `enid,category,title,author,intro,cover_url,progress,total_count,publish_count,is_finished,remote_group,custom_group,is_pinned,in_library,last_studied_at,kind,alias_id,class_id`

func scanProduct(sc interface{ Scan(...any) error }) (Product, error) {
	var p Product
	var fin, pin, inLib int
	err := sc.Scan(&p.Enid, &p.Category, &p.Title, &p.Author, &p.Intro, &p.Cover, &p.Progress, &p.TotalCount, &p.PublishCount, &fin, &p.RemoteGroup, &p.CustomGroup, &pin, &inLib, &p.LastStudiedAt, &p.Kind, &p.AliasID, &p.ClassID)
	p.IsFinished, p.Pinned, p.InLibrary = fin == 1, pin == 1, inLib == 1
	return p, err
}

func queryProducts(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]Product, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SyncProducts 用远程列表同步某分类：更新远程字段、保留本地字段（自定义分组/置顶/最近学习/已缓存课程目录与元数据），并将不在远程已购列表的旧项降级为 in_library=0（绝不误删已缓存内容）。
func (d *DB) SyncProducts(category string, list []Product) error {
	return d.SyncAccountProducts("", category, list)
}

// ActivateLibrary 只恢复明确记录了归属的已购关系，不把旧库全局标记归给首个登录账号。
func (d *DB) ActivateLibrary(uid string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = switchLearningAccount(tx, uid); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE products SET in_library=0, remote_group='' WHERE in_library=1`); err != nil {
		return err
	}
	if uid != "" {
		_, err = tx.Exec(`UPDATE products AS p SET in_library=1, sort_order=l.sort_order, remote_group=l.remote_group
    FROM account_library AS l WHERE l.uid=? AND p.enid=l.enid AND p.category=l.category`, uid)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SyncAccountProducts 将账号快照与当前书房投影一起提交。
func (d *DB) SyncAccountProducts(uid, category string, list []Product) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := d.now().Unix()
	keep := map[string]bool{}
	for i, p := range list {
		if p.Enid == "" {
			continue
		}
		keep[p.Enid] = true
		_, err := tx.Exec(`INSERT INTO products(enid,category,kind,alias_id,class_id,title,author,intro,cover_url,total_count,publish_count,progress,is_finished,remote_group,in_library,sort_order,last_studied_at,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?)
ON CONFLICT(enid) DO UPDATE SET category=excluded.category, kind=excluded.kind,
 alias_id=CASE WHEN excluded.alias_id<>'' THEN excluded.alias_id ELSE products.alias_id END,
 class_id=CASE WHEN excluded.class_id<>0 THEN excluded.class_id ELSE products.class_id END,
 title=excluded.title, author=excluded.author, intro=excluded.intro,
 cover_url=CASE WHEN excluded.cover_url<>'' THEN excluded.cover_url ELSE products.cover_url END,
 total_count=excluded.total_count, publish_count=excluded.publish_count,
 progress=CASE WHEN products.kind='course' AND products.course_json<>'' AND excluded.publish_count>0
 AND excluded.publish_count>(SELECT COUNT(*) FROM articles WHERE product_enid=excluded.enid AND seq>=0)
 THEN CASE WHEN excluded.progress>=100 OR excluded.progress<=0
  THEN (SELECT COALESCE(SUM(is_read),0)*100/excluded.publish_count FROM articles WHERE product_enid=excluded.enid AND seq>=0)
  ELSE MAX(excluded.progress, (SELECT COALESCE(SUM(is_read),0)*100/excluded.publish_count FROM articles WHERE product_enid=excluded.enid AND seq>=0)) END
 ELSE MAX(products.progress, excluded.progress) END, is_finished=excluded.is_finished, remote_group=excluded.remote_group,
 in_library=1, sort_order=excluded.sort_order, last_studied_at=MAX(products.last_studied_at, excluded.last_studied_at), updated_at=excluded.updated_at`,
			p.Enid, category, nz(p.Kind, defaultKindForCategory(category)), p.AliasID, p.ClassID, p.Title, p.Author, p.Intro, p.Cover, p.TotalCount, p.PublishCount, p.Progress, b2i(p.IsFinished), p.RemoteGroup, i, p.LastStudiedAt, now)
		if err != nil {
			return err
		}
		if err := indexDoc(tx, "product", p.Enid, p.Enid, p.Title, p.Author+" "+p.Intro); err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT enid FROM products WHERE category=? AND in_library=1`, category)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			rows.Close()
			return err
		}
		if !keep[e] {
			stale = append(stale, e)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range stale {
		if _, err := tx.Exec(`UPDATE products SET in_library=0, updated_at=? WHERE enid=?`, now, e); err != nil {
			return err
		}
	}
	if uid != "" {
		if _, err = tx.Exec(`DELETE FROM account_library WHERE uid=? AND category=?`, uid, category); err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO account_library(uid,category,enid,sort_order,remote_group)
 SELECT ?,category,enid,sort_order,remote_group FROM products WHERE category=? AND in_library=1`, uid, category); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func defaultKindForCategory(cat string) string {
	switch cat {
	case "ebook":
		return "ebook"
	case "odob":
		return "odob"
	default:
		return "course"
	}
}

func upsertCatalogProductExec(x execer, p Product, now int64, updateFinished bool) error {
	if strings.TrimSpace(p.Enid) == "" {
		return nil
	}
	cat := nz(p.Category, "bauhinia")
	explicitKind := strings.TrimSpace(p.Kind)
	insertKind := nz(explicitKind, defaultKindForCategory(cat))
	finishedClause := ""
	if updateFinished {
		finishedClause = "\n is_finished=excluded.is_finished,"
	}
	_, err := x.Exec(`INSERT INTO products(enid,category,kind,alias_id,class_id,title,author,intro,cover_url,total_count,publish_count,progress,is_finished,remote_group,in_library,last_studied_at,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,?,?)
ON CONFLICT(enid) DO UPDATE SET
 category=CASE WHEN excluded.category<>'' THEN excluded.category ELSE products.category END,
 kind=CASE WHEN ?<>'' THEN ? ELSE products.kind END,
 alias_id=CASE WHEN excluded.alias_id<>'' THEN excluded.alias_id ELSE products.alias_id END,
 title=CASE WHEN excluded.title<>'' THEN excluded.title ELSE products.title END,
 author=CASE WHEN excluded.author<>'' THEN excluded.author ELSE products.author END,
 intro=CASE WHEN excluded.intro<>'' THEN excluded.intro ELSE products.intro END,
 cover_url=CASE WHEN excluded.cover_url<>'' THEN excluded.cover_url ELSE products.cover_url END,
 class_id=CASE WHEN excluded.class_id<>0 THEN excluded.class_id ELSE products.class_id END,
 total_count=CASE WHEN excluded.total_count<>0 THEN excluded.total_count ELSE products.total_count END,
 publish_count=CASE WHEN excluded.publish_count<>0 THEN excluded.publish_count ELSE products.publish_count END,`+finishedClause+`
 progress=CASE WHEN products.kind='course' AND products.course_json<>'' THEN products.progress ELSE MAX(products.progress, excluded.progress) END,
 last_studied_at=MAX(products.last_studied_at, excluded.last_studied_at),
 updated_at=excluded.updated_at`,
		p.Enid, cat, insertKind, p.AliasID, p.ClassID, p.Title, p.Author, p.Intro, p.Cover, p.TotalCount, p.PublishCount, p.Progress, b2i(p.IsFinished), p.RemoteGroup, p.LastStudiedAt, now,
		explicitKind, explicitKind)
	if err == nil && strings.TrimSpace(p.Title) != "" {
		_ = indexDoc(x, "product", p.Enid, p.Enid, p.Title, p.Author+" "+p.Intro)
	}
	return err
}

// UpsertProduct 插入或更新单个已购产品的远程字段。
func (d *DB) UpsertProduct(p Product) error {
	_, err := d.sql.Exec(`INSERT INTO products(enid,category,kind,alias_id,class_id,title,author,intro,cover_url,total_count,publish_count,progress,is_finished,remote_group,in_library,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?)
ON CONFLICT(enid) DO UPDATE SET
 category=CASE WHEN excluded.category<>'' THEN excluded.category ELSE products.category END,
 kind=CASE WHEN excluded.kind<>'' THEN excluded.kind ELSE products.kind END,
 alias_id=CASE WHEN excluded.alias_id<>'' THEN excluded.alias_id ELSE products.alias_id END,
 title=CASE WHEN excluded.title<>'' THEN excluded.title ELSE products.title END,
 author=CASE WHEN excluded.author<>'' THEN excluded.author ELSE products.author END,
 intro=CASE WHEN excluded.intro<>'' THEN excluded.intro ELSE products.intro END,
 cover_url=CASE WHEN excluded.cover_url<>'' THEN excluded.cover_url ELSE products.cover_url END,
 class_id=CASE WHEN excluded.class_id<>0 THEN excluded.class_id ELSE products.class_id END,
 total_count=CASE WHEN excluded.total_count<>0 THEN excluded.total_count ELSE products.total_count END,
 publish_count=CASE WHEN excluded.publish_count<>0 THEN excluded.publish_count ELSE products.publish_count END,
 in_library=1,
 updated_at=excluded.updated_at`,
		p.Enid, nz(p.Category, "bauhinia"), nz(p.Kind, "course"), p.AliasID, p.ClassID, p.Title, p.Author, p.Intro, p.Cover, p.TotalCount, p.PublishCount, p.Progress, b2i(p.IsFinished), p.RemoteGroup, d.now().Unix())
	if err == nil && strings.TrimSpace(p.Title) != "" {
		_ = indexDoc(d.sql, "product", p.Enid, p.Enid, p.Title, p.Author+" "+p.Intro)
	}
	return err
}

// UpsertCatalogProduct 缓存官方全库浏览/试读的产品元数据：新记录标记 in_library=0（不污染已购书房），已购记录保持 in_library=1，且不覆盖已有 is_finished。
func (d *DB) UpsertCatalogProduct(p Product) error {
	return upsertCatalogProductExec(d.sql, p, d.now().Unix(), false)
}

// UpsertCourseProduct 保存课程详情同步回来的产品元数据：新记录标记 in_library=0，已购记录保持 in_library=1，并权威更新 is_finished。
func (d *DB) UpsertCourseProduct(p Product) error {
	return upsertCatalogProductExec(d.sql, p, d.now().Unix(), true)
}

// BatchUpsertCatalogProducts 在单个事务内批量写入官方目录/最近学习的课程、听书、电子书元数据（in_library=0 不污染已购书架，且不覆盖已有 is_finished）。
func (d *DB) BatchUpsertCatalogProducts(list []Product) error {
	if len(list) == 0 {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := d.now().Unix()
	for _, p := range list {
		if strings.TrimSpace(p.Enid) == "" {
			continue
		}
		if err := upsertCatalogProductExec(tx, p, now, false); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CountLibraryProducts 统计分类下已购项目数。
func (d *DB) CountLibraryProducts(category string) (int, error) {
	var n int
	err := d.sql.QueryRow("SELECT COUNT(*) FROM products WHERE category=? AND in_library=1", category).Scan(&n)
	return n, err
}

// ListProducts 列出某分类（空为全部）的已购书房产品：置顶优先，再按远程顺序。
func (d *DB) ListProducts(category string) ([]Product, error) {
	if category == "" {
		return queryProducts(d.sql, `SELECT `+productCols+` FROM products WHERE in_library=1 ORDER BY is_pinned DESC, sort_order`)
	}
	return queryProducts(d.sql, `SELECT `+productCols+` FROM products WHERE category=? AND in_library=1 ORDER BY is_pinned DESC, sort_order`, category)
}

// LibraryEnidSet 返回本地已购书房中全部产品的 enid 与 alias_id 集合，供官方全库标记 inShelf。
func (d *DB) LibraryEnidSet() map[string]bool {
	out := map[string]bool{}
	rows, err := d.sql.Query(`SELECT enid, alias_id FROM products WHERE in_library=1`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var enid, alias string
		if err := rows.Scan(&enid, &alias); err == nil {
			if enid != "" {
				out[enid] = true
			}
			if alias != "" {
				out[alias] = true
			}
		}
	}
	return out
}

// GetProduct 读取单个产品。
func (d *DB) GetProduct(enid string) (Product, error) {
	p, err := scanProduct(d.sql.QueryRow(`SELECT `+productCols+` FROM products WHERE enid=?`, enid))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// GetProductByEnidOrAlias 按商品 enid 或听书 alias_id 查找产品。
func (d *DB) GetProductByEnidOrAlias(id string) (Product, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Product{}, ErrNotFound
	}
	p, err := d.GetProduct(id)
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}
	p, err = scanProduct(d.sql.QueryRow(`SELECT `+productCols+` FROM products WHERE alias_id=? AND alias_id<>'' ORDER BY in_library DESC, updated_at DESC LIMIT 1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// UpdateProductAlias 更新指定产品的 alias_id 双向映射。
func (d *DB) UpdateProductAlias(enid, aliasID string) error {
	enid = strings.TrimSpace(enid)
	aliasID = strings.TrimSpace(aliasID)
	if enid == "" || aliasID == "" {
		return nil
	}
	_, err := d.sql.Exec(`UPDATE products SET alias_id=?, updated_at=? WHERE enid=?`, aliasID, d.now().Unix(), enid)
	return err
}

// PatchProduct 修改本地字段。
func (d *DB) PatchProduct(enid string, customGroup *string, pinned *bool) (Product, error) {
	if customGroup != nil {
		if _, err := d.sql.Exec(`UPDATE products SET custom_group=? WHERE enid=?`, strings.TrimSpace(*customGroup), enid); err != nil {
			return Product{}, err
		}
	}
	if pinned != nil {
		if _, err := d.sql.Exec(`UPDATE products SET is_pinned=? WHERE enid=?`, b2i(*pinned), enid); err != nil {
			return Product{}, err
		}
	}
	return d.GetProduct(enid)
}

// SetCourseJSON 缓存课程详情 JSON 并同步记录目录同步时间。
func (d *DB) SetCourseJSON(enid, js string) error {
	_, err := d.sql.Exec(`UPDATE products SET course_json=?, course_synced_at=? WHERE enid=?`, js, d.now().Unix(), enid)
	return err
}

// SetCourseSyncedAt 显式设置课程目录同步时间戳（Unix 秒，0 表示尚未记录同步时间）。
func (d *DB) SetCourseSyncedAt(enid string, ts int64) error {
	_, err := d.sql.Exec(`UPDATE products SET course_synced_at=? WHERE enid=?`, ts, enid)
	return err
}

// CourseJSONWithSyncTime 读取课程详情缓存及上次目录同步时间戳（Unix 秒）。
func (d *DB) CourseJSONWithSyncTime(enid string) (string, int64, error) {
	var s string
	var syncedAt int64
	err := d.sql.QueryRow(`SELECT course_json, course_synced_at FROM products WHERE enid=?`, enid).Scan(&s, &syncedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return s, syncedAt, err
}

// CourseJSON 读取课程详情缓存。
func (d *DB) CourseJSON(enid string) (string, error) {
	s, _, err := d.CourseJSONWithSyncTime(enid)
	return s, err
}

// RecentProducts 本地最近学习。
func (d *DB) RecentProducts(limit int) ([]Product, error) {
	return queryProducts(d.sql, `SELECT `+productCols+` FROM products WHERE in_library=1 AND last_studied_at>0 ORDER BY last_studied_at DESC LIMIT ?`, limit)
}

// TouchProduct 更新最近学习时间。
func (d *DB) TouchProduct(enid string, ts int64) error {
	_, err := d.sql.Exec(`UPDATE products SET last_studied_at=MAX(last_studied_at,?) WHERE enid=?`, ts, enid)
	return err
}

func nz(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

func indexDoc(x execer, docType, docID, productEnid, title, body string) error {
	if _, err := x.Exec(`DELETE FROM search_index WHERE doc_type=? AND doc_id=?`, docType, docID); err != nil {
		return err
	}
	_, err := x.Exec(`INSERT INTO search_index(doc_type,doc_id,product_enid,title,body) VALUES(?,?,?,?,?)`, docType, docID, productEnid, title, body)
	return err
}

// 切换书房和本地学习数据使用同一事务。课程内容缓存共用，学习进度独立。
// 未绑定的历史记录保留在原作用域，不猜测其归属，也不暴露给退出后的访客。
func switchLearningAccount(tx *sql.Tx, uid string) error {
	var old string
	if err := tx.QueryRow(`SELECT scope FROM learning_account`).Scan(&old); err != nil {
		return err
	}
	next := "guest"
	if uid != "" {
		next = "uid:" + uid
	}
	if next == old {
		return nil
	}

	for _, q := range []string{
		`DELETE FROM account_article_progress WHERE owner=?`,
		`INSERT INTO account_article_progress(owner,kind,enid,is_read,listen_position,last_studied_at)
		 SELECT ?,kind,enid,is_read,listen_position,last_studied_at FROM articles WHERE is_read<>0 OR listen_position<>0 OR last_studied_at<>0`,
		`DELETE FROM account_product_progress WHERE owner=?`,
		`INSERT INTO account_product_progress(owner,enid,last_studied_at,progress,is_pinned,custom_group)
		 SELECT ?,enid,last_studied_at,progress,is_pinned,custom_group FROM products WHERE last_studied_at<>0 OR progress<>0 OR is_pinned<>0 OR custom_group<>''`,
	} {
		if _, err := tx.Exec(q, old); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE articles SET is_read=0,listen_position=0,last_studied_at=0 WHERE is_read<>0 OR listen_position<>0 OR last_studied_at<>0;
		UPDATE products SET last_studied_at=0,progress=0,is_pinned=0,custom_group='' WHERE last_studied_at<>0 OR progress<>0 OR is_pinned<>0 OR custom_group<>''`); err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE articles AS a SET is_read=p.is_read,listen_position=p.listen_position,last_studied_at=p.last_studied_at
		 FROM account_article_progress AS p WHERE p.owner=? AND a.kind=p.kind AND a.enid=p.enid`,
		`UPDATE products AS p SET last_studied_at=s.last_studied_at,progress=s.progress,is_pinned=s.is_pinned,custom_group=s.custom_group
		 FROM account_product_progress AS s WHERE s.owner=? AND p.enid=s.enid`,
		`UPDATE learning_account SET scope=?`,
	} {
		if _, err := tx.Exec(q, next); err != nil {
			return err
		}
	}
	return nil
}
