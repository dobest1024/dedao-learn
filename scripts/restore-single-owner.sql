-- 仅推荐在无法使用应用内「认领旧数据」（POST /api/account/claim-legacy）时作为离线应急脚本使用。
-- 仅适用于能确认全部旧记录（owner=''）都属于当前已登录账号的个人库。请先彻底退出应用。
-- 执行前请在 shell 设置 `umask 077` 以确保生成的备份数据库文件权限为 0600：
--   umask 077 && sqlite3 -bail "/path/to/learn.db" < scripts/restore-single-owner.sql
-- 备份文件若已存在、未登录或为 uid:__authed__，脚本会立即中止且不覆盖。
.bail on
PRAGMA foreign_keys=ON;
VACUUM INTO 'learn-before-account-restore.db';
BEGIN IMMEDIATE;
CREATE TEMP TABLE destination (
    scope TEXT NOT NULL CHECK (scope GLOB 'uid:?*' AND scope <> 'uid:__authed__')
);
INSERT INTO destination VALUES ((SELECT scope FROM learning_account));

-- 1. 若存在同 (owner, id) 冲突，保留目标账号已有记录并清理旧 owner='' 行；无冲突行直接归属当前账号。
DELETE FROM highlights WHERE owner='' AND EXISTS (SELECT 1 FROM highlights n WHERE n.owner=(SELECT scope FROM destination) AND n.id=highlights.id);
UPDATE highlights SET owner=(SELECT scope FROM destination) WHERE owner='';

DELETE FROM action_items WHERE owner='' AND EXISTS (SELECT 1 FROM action_items n WHERE n.owner=(SELECT scope FROM destination) AND n.id=action_items.id);
UPDATE action_items SET owner=(SELECT scope FROM destination) WHERE owner='';

DELETE FROM study_topics WHERE owner='' AND EXISTS (SELECT 1 FROM study_topics n WHERE n.owner=(SELECT scope FROM destination) AND n.id=study_topics.id);
UPDATE study_topics SET owner=(SELECT scope FROM destination) WHERE owner='';

DELETE FROM study_topic_sources WHERE owner='' AND EXISTS (SELECT 1 FROM study_topic_sources n WHERE n.owner=(SELECT scope FROM destination) AND n.id=study_topic_sources.id);
UPDATE study_topic_sources SET owner=(SELECT scope FROM destination) WHERE owner='';

DELETE FROM mental_models WHERE owner='' AND EXISTS (SELECT 1 FROM mental_models n WHERE n.owner=(SELECT scope FROM destination) AND n.id=mental_models.id);
UPDATE mental_models SET owner=(SELECT scope FROM destination) WHERE owner='';

DELETE FROM ai_threads WHERE owner='' AND EXISTS (SELECT 1 FROM ai_threads n WHERE n.owner=(SELECT scope FROM destination) AND n.id=ai_threads.id);
UPDATE ai_threads SET owner=(SELECT scope FROM destination) WHERE owner='';

DELETE FROM activity_history WHERE owner='' AND EXISTS (SELECT 1 FROM activity_history n WHERE n.owner=(SELECT scope FROM destination) AND n.id=activity_history.id);
UPDATE activity_history SET owner=(SELECT scope FROM destination) WHERE owner='';

-- 2. review_cards 需同时处理 (owner, id) 与 UNIQUE(owner, source_id) 冲突（保留 reps 更高或 last_review_at 更新者）。
DELETE FROM review_cards WHERE owner='' AND EXISTS (
    SELECT 1 FROM review_cards n
    WHERE n.owner=(SELECT scope FROM destination) AND n.id=review_cards.id
      AND (n.reps > review_cards.reps OR (n.reps = review_cards.reps AND n.last_review_at >= review_cards.last_review_at))
);
DELETE FROM review_cards WHERE owner=(SELECT scope FROM destination) AND EXISTS (
    SELECT 1 FROM review_cards o
    WHERE o.owner='' AND o.id=review_cards.id
      AND (o.reps > review_cards.reps OR (o.reps = review_cards.reps AND o.last_review_at > review_cards.last_review_at))
);
DELETE FROM review_cards WHERE owner='' AND source_id IS NOT NULL AND TRIM(source_id) <> '' AND EXISTS (
    SELECT 1 FROM review_cards n
    WHERE n.owner=(SELECT scope FROM destination) AND n.source_id=review_cards.source_id
      AND (n.reps > review_cards.reps OR (n.reps = review_cards.reps AND n.last_review_at >= review_cards.last_review_at))
);
DELETE FROM review_cards WHERE owner=(SELECT scope FROM destination) AND source_id IS NOT NULL AND TRIM(source_id) <> '' AND EXISTS (
    SELECT 1 FROM review_cards o
    WHERE o.owner='' AND o.source_id=review_cards.source_id
      AND (o.reps > review_cards.reps OR (o.reps = review_cards.reps AND o.last_review_at > review_cards.last_review_at))
);
UPDATE review_cards SET owner=(SELECT scope FROM destination) WHERE owner='';

-- 3. 学习脉搏直接归属。
UPDATE study_pulses SET owner=(SELECT scope FROM destination) WHERE owner='';

-- 4. 合并单讲与课程进度快照（MAX(is_read)、保留已有断点、MAX(last_studied_at)、MAX(is_pinned)、非空 custom_group）。
INSERT INTO account_article_progress(owner, kind, enid, is_read, listen_position, last_studied_at)
SELECT (SELECT scope FROM destination), kind, enid, is_read, listen_position, last_studied_at
FROM account_article_progress WHERE owner=''
ON CONFLICT(owner, kind, enid) DO UPDATE SET
    is_read = MAX(account_article_progress.is_read, excluded.is_read),
    listen_position = CASE WHEN account_article_progress.last_studied_at > 0 THEN account_article_progress.listen_position ELSE excluded.listen_position END,
    last_studied_at = MAX(account_article_progress.last_studied_at, excluded.last_studied_at);

UPDATE articles AS a
SET is_read = MAX(a.is_read, p.is_read),
    listen_position = CASE WHEN a.last_studied_at > 0 THEN a.listen_position ELSE p.listen_position END,
    last_studied_at = MAX(a.last_studied_at, p.last_studied_at)
FROM account_article_progress AS p
WHERE p.owner='' AND p.kind=a.kind AND p.enid=a.enid;

INSERT INTO account_product_progress(owner, enid, last_studied_at, progress, is_pinned, custom_group)
SELECT (SELECT scope FROM destination), enid, last_studied_at, progress, is_pinned, custom_group
FROM account_product_progress WHERE owner=''
ON CONFLICT(owner, enid) DO UPDATE SET
    progress = MAX(account_product_progress.progress, excluded.progress),
    last_studied_at = MAX(account_product_progress.last_studied_at, excluded.last_studied_at),
    is_pinned = MAX(account_product_progress.is_pinned, excluded.is_pinned),
    custom_group = CASE WHEN account_product_progress.custom_group <> '' THEN account_product_progress.custom_group ELSE excluded.custom_group END;

UPDATE products AS p
SET progress = MAX(p.progress, s.progress),
    last_studied_at = MAX(p.last_studied_at, s.last_studied_at),
    is_pinned = MAX(p.is_pinned, s.is_pinned),
    custom_group = CASE WHEN p.custom_group <> '' THEN p.custom_group ELSE s.custom_group END
FROM account_product_progress AS s
WHERE s.owner='' AND s.enid=p.enid;

DELETE FROM account_article_progress WHERE owner='';
DELETE FROM account_product_progress WHERE owner='';

-- 5. 仅迁移个人向量（highlight / mental_model），共享文档保持 owner=''。
DELETE FROM doc_embeddings WHERE owner='' AND doc_type IN ('highlight','mental_model') AND EXISTS (
    SELECT 1 FROM doc_embeddings n WHERE n.owner=(SELECT scope FROM destination) AND n.doc_key=doc_embeddings.doc_key AND n.updated_at >= doc_embeddings.updated_at
);
DELETE FROM doc_embeddings WHERE owner=(SELECT scope FROM destination) AND doc_type IN ('highlight','mental_model') AND EXISTS (
    SELECT 1 FROM doc_embeddings o WHERE o.owner='' AND o.doc_key=doc_embeddings.doc_key AND o.updated_at > doc_embeddings.updated_at
);
UPDATE doc_embeddings SET owner=(SELECT scope FROM destination) WHERE owner='' AND doc_type IN ('highlight','mental_model');

COMMIT;
