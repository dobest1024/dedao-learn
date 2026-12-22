-- 仅适用于能确认全部旧记录都属于当前账号的个人库。请先退出应用。
-- 使用 sqlite3 命令行执行。备份已存在、未登录或复习来源冲突时停止，不覆盖。
.bail on
PRAGMA foreign_keys=ON;
VACUUM INTO 'learn-before-account-restore.db';
BEGIN IMMEDIATE;
CREATE TEMP TABLE destination (
    scope TEXT NOT NULL CHECK (scope GLOB 'uid:?*' AND scope <> 'uid:__authed__')
);
INSERT INTO destination VALUES ((SELECT scope FROM learning_account));

UPDATE highlights SET owner=(SELECT scope FROM destination) WHERE owner='';
UPDATE action_items SET owner=(SELECT scope FROM destination) WHERE owner='';
UPDATE review_cards SET owner=(SELECT scope FROM destination) WHERE owner='';
UPDATE study_pulses SET owner=(SELECT scope FROM destination) WHERE owner='';

-- 仅恢复尚未产生新学习记录的断点。切换账号时会自动保存当前账号的进度。
UPDATE articles AS a
SET is_read=p.is_read,listen_position=p.listen_position,last_studied_at=p.last_studied_at
FROM account_article_progress AS p
WHERE p.owner='' AND p.kind=a.kind AND p.enid=a.enid
  AND a.last_studied_at=0 AND a.listen_position=0 AND a.is_read=0;

UPDATE products AS p
SET last_studied_at=s.last_studied_at,progress=MAX(p.progress,s.progress)
FROM account_product_progress AS s
WHERE s.owner='' AND s.enid=p.enid AND p.last_studied_at=0;

DELETE FROM account_article_progress WHERE owner='';
DELETE FROM account_product_progress WHERE owner='';
COMMIT;
