-- 细品得到本地知识库 schema（幂等，可重复执行）

CREATE TABLE IF NOT EXISTS products (
    enid TEXT PRIMARY KEY,
    category TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'course',
    alias_id TEXT NOT NULL DEFAULT '',
    class_id INTEGER NOT NULL DEFAULT 0,
    title TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    intro TEXT NOT NULL DEFAULT '',
    cover_url TEXT NOT NULL DEFAULT '',
    total_count INTEGER NOT NULL DEFAULT 0,
    publish_count INTEGER NOT NULL DEFAULT 0,
    progress INTEGER NOT NULL DEFAULT 0,
    is_finished INTEGER NOT NULL DEFAULT 0,
    remote_group TEXT NOT NULL DEFAULT '',
    custom_group TEXT NOT NULL DEFAULT '',
    is_pinned INTEGER NOT NULL DEFAULT 0,
    in_library INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    last_studied_at INTEGER NOT NULL DEFAULT 0,
    course_json TEXT NOT NULL DEFAULT '',
    course_synced_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_products_category ON products(category, sort_order);
CREATE INDEX IF NOT EXISTS idx_products_alias ON products(alias_id);

CREATE TABLE IF NOT EXISTS articles (
    kind TEXT NOT NULL,
    enid TEXT NOT NULL,
    product_enid TEXT NOT NULL DEFAULT '',
    chapter_id TEXT NOT NULL DEFAULT '',
    order_num INTEGER NOT NULL DEFAULT 0,
    seq INTEGER NOT NULL DEFAULT 0,
    title TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    publish_time INTEGER NOT NULL DEFAULT 0,
    duration INTEGER NOT NULL DEFAULT 0,
    has_video INTEGER NOT NULL DEFAULT 0,
    is_read INTEGER NOT NULL DEFAULT 0,
    is_free_try INTEGER NOT NULL DEFAULT 0,
    audio_alias_id TEXT NOT NULL DEFAULT '',
    local_audio_path TEXT NOT NULL DEFAULT '',
    listen_position REAL NOT NULL DEFAULT 0,
    blocks_json TEXT NOT NULL DEFAULT '',
    plain_text TEXT NOT NULL DEFAULT '',
    detail_json TEXT NOT NULL DEFAULT '',
    last_studied_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (kind, enid)
);
CREATE INDEX IF NOT EXISTS idx_articles_product ON articles(product_enid, seq);
CREATE INDEX IF NOT EXISTS idx_articles_alias ON articles(audio_alias_id);

CREATE TABLE IF NOT EXISTS elites (
    kind TEXT NOT NULL,
    enid TEXT NOT NULL,
    idx INTEGER NOT NULL,
    text TEXT NOT NULL,
    PRIMARY KEY (kind, enid, idx)
);

CREATE TABLE IF NOT EXISTS highlights (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    product_enid TEXT NOT NULL DEFAULT '',
    product_title TEXT NOT NULL DEFAULT '',
    lesson_kind TEXT NOT NULL DEFAULT 'course',
    lesson_enid TEXT NOT NULL,
    lesson_title TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT '',
    block_index INTEGER NOT NULL DEFAULT 0,
    start_offset INTEGER NOT NULL DEFAULT 0,
    end_offset INTEGER NOT NULL DEFAULT 0,
    text TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    audio_time REAL NOT NULL DEFAULT -1,
    color TEXT NOT NULL DEFAULT 'amber',
    metadata TEXT NOT NULL DEFAULT '{}',
    is_quote INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (owner, id)
);
CREATE INDEX IF NOT EXISTS idx_highlights_created ON highlights(owner, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_highlights_lesson ON highlights(owner, lesson_kind, lesson_enid);
CREATE INDEX IF NOT EXISTS idx_highlights_product ON highlights(owner, product_enid, lesson_enid, created_at);

CREATE TABLE IF NOT EXISTS study_pulses (
    owner TEXT NOT NULL DEFAULT '',
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_enid TEXT NOT NULL DEFAULT '',
    lesson_enid TEXT NOT NULL DEFAULT '',
    modality TEXT NOT NULL,
    seconds INTEGER NOT NULL,
    day_date TEXT NOT NULL,
    hour_of_day INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_pulses_day ON study_pulses(owner, day_date);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_cache (
    key TEXT PRIMARY KEY,
    content TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS ai_cards (
    target_key TEXT PRIMARY KEY,
    target_kind TEXT NOT NULL DEFAULT 'course',
    target_id TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    source_title TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT '',
    model_label TEXT NOT NULL DEFAULT '',
    is_fallback INTEGER NOT NULL DEFAULT 0,
    slides_json TEXT NOT NULL DEFAULT '[]',
    updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS ebook_chunks (
    enid TEXT NOT NULL,
    chapter_id TEXT NOT NULL,
    idx INTEGER NOT NULL,
    layout TEXT NOT NULL,
    data TEXT NOT NULL,
    page_count INTEGER NOT NULL DEFAULT -1,
    next_idx INTEGER NOT NULL DEFAULT -1,
    is_end INTEGER NOT NULL DEFAULT -1,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (enid, chapter_id, idx, layout)
);
CREATE INDEX IF NOT EXISTS idx_ebook_chunks_book_layout ON ebook_chunks(enid, layout);

CREATE TABLE IF NOT EXISTS downloads (
    kind TEXT NOT NULL,
    enid TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    error TEXT NOT NULL DEFAULT '',
    path TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (kind, enid)
);

CREATE TABLE IF NOT EXISTS entity_cache (
    namespace TEXT NOT NULL,
    cache_key TEXT NOT NULL,
    payload TEXT NOT NULL,
    auth_state INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (namespace, cache_key)
);
CREATE INDEX IF NOT EXISTS idx_entity_cache_ns ON entity_cache(namespace, updated_at);

CREATE VIRTUAL TABLE IF NOT EXISTS search_index USING fts5(
    doc_type UNINDEXED,
    doc_id UNINDEXED,
    product_enid UNINDEXED,
    title,
    body,
    tokenize = 'trigram'
);

CREATE TABLE IF NOT EXISTS review_cards (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    source_type TEXT NOT NULL DEFAULT 'highlight',
    source_id TEXT,
    product_enid TEXT NOT NULL DEFAULT '',
    product_title TEXT NOT NULL DEFAULT '',
    lesson_kind TEXT NOT NULL DEFAULT 'course',
    lesson_enid TEXT NOT NULL DEFAULT '',
    lesson_title TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT '',
    block_index INTEGER NOT NULL DEFAULT 0,
    audio_time REAL NOT NULL DEFAULT -1,
    front TEXT NOT NULL DEFAULT '',
    back TEXT NOT NULL DEFAULT '',
    stability REAL NOT NULL DEFAULT 0,
    difficulty REAL NOT NULL DEFAULT 5,
    reps INTEGER NOT NULL DEFAULT 0,
    lapses INTEGER NOT NULL DEFAULT 0,
    state INTEGER NOT NULL DEFAULT 0,
    due_at INTEGER NOT NULL,
    last_review_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (owner, id),
    UNIQUE(owner, source_id)
);
CREATE INDEX IF NOT EXISTS idx_review_cards_due ON review_cards(owner, due_at, state);
CREATE INDEX IF NOT EXISTS idx_review_cards_product ON review_cards(owner, product_enid);

CREATE TABLE IF NOT EXISTS action_items (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    highlight_id TEXT NOT NULL DEFAULT '',
    product_enid TEXT NOT NULL DEFAULT '',
    product_title TEXT NOT NULL DEFAULT '',
    lesson_kind TEXT NOT NULL DEFAULT 'course',
    lesson_enid TEXT NOT NULL DEFAULT '',
    lesson_title TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open',
    due_date TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    completed_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (owner, id)
);
CREATE INDEX IF NOT EXISTS idx_action_items_status ON action_items(owner, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_action_items_product ON action_items(owner, product_enid, created_at DESC);

-- ───── AI 时代深度学习升级（AI 对话持久化 / 电子书全文入脑 / 向量检索 / 专题研究本 / 思维模型库）─────

CREATE TABLE IF NOT EXISTS search_doc_rowids (
    doc_type TEXT NOT NULL,
    doc_id TEXT NOT NULL,
    row_id INTEGER NOT NULL,
    PRIMARY KEY (doc_type, doc_id)
);

CREATE TABLE IF NOT EXISTS ai_threads (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    kind TEXT NOT NULL,
    target_key TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    messages_json TEXT NOT NULL DEFAULT '[]',
    citations_json TEXT NOT NULL DEFAULT '[]',
    product_enids_json TEXT NOT NULL DEFAULT '[]',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (owner, id)
);
CREATE INDEX IF NOT EXISTS idx_ai_threads_target ON ai_threads(owner, kind, target_key, updated_at);

CREATE TABLE IF NOT EXISTS ebook_chapter_texts (
    enid TEXT NOT NULL,
    chapter_id TEXT NOT NULL,
    chapter_title TEXT NOT NULL DEFAULT '',
    plain_text TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (enid, chapter_id)
);
CREATE INDEX IF NOT EXISTS idx_ebook_chapter_texts_updated ON ebook_chapter_texts(updated_at);

CREATE TABLE IF NOT EXISTS doc_embeddings (
    owner TEXT NOT NULL DEFAULT '',
    doc_key TEXT NOT NULL,
    doc_type TEXT NOT NULL,
    product_enid TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL,
    dim INTEGER NOT NULL,
    vec BLOB NOT NULL,
    text_hash TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (owner, doc_key)
);
CREATE INDEX IF NOT EXISTS idx_doc_embeddings_model ON doc_embeddings(owner, model);

CREATE TABLE IF NOT EXISTS study_topics (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    living_doc TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (owner, id)
);

CREATE TABLE IF NOT EXISTS study_topic_sources (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    topic_id TEXT NOT NULL,
    source_kind TEXT NOT NULL,
    product_enid TEXT NOT NULL DEFAULT '',
    lesson_kind TEXT NOT NULL DEFAULT '',
    lesson_enid TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    snippet TEXT NOT NULL DEFAULT '',
    added_at INTEGER NOT NULL,
    PRIMARY KEY (owner, id)
);
CREATE INDEX IF NOT EXISTS idx_study_topic_sources_topic ON study_topic_sources(owner, topic_id, added_at);

CREATE TABLE IF NOT EXISTS mental_models (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    name TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    boundaries TEXT NOT NULL DEFAULT '',
    pitfalls TEXT NOT NULL DEFAULT '',
    my_cases TEXT NOT NULL DEFAULT '',
    source_product_enid TEXT NOT NULL DEFAULT '',
    source_product_title TEXT NOT NULL DEFAULT '',
    source_lesson_kind TEXT NOT NULL DEFAULT '',
    source_lesson_enid TEXT NOT NULL DEFAULT '',
    source_lesson_title TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT '',
    use_count INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (owner, id)
);
CREATE INDEX IF NOT EXISTS idx_mental_models_category ON mental_models(owner, category, updated_at);

-- 每个账号的已购关系。products.in_library 是当前账号的查询投影，正文继续共用。
CREATE TABLE IF NOT EXISTS account_library (
    uid TEXT NOT NULL,
    category TEXT NOT NULL,
    enid TEXT NOT NULL,
    sort_order INTEGER NOT NULL,
    remote_group TEXT NOT NULL,
    PRIMARY KEY(uid, category, enid)
);

-- 全局活动与任务历史记录
CREATE TABLE IF NOT EXISTS activity_history (
    owner TEXT NOT NULL DEFAULT '',
    id TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'queued',
    summary TEXT NOT NULL DEFAULT '',
    target_key TEXT NOT NULL DEFAULT '',
    product_enid TEXT NOT NULL DEFAULT '',
    lesson_kind TEXT NOT NULL DEFAULT '',
    lesson_enid TEXT NOT NULL DEFAULT '',
    asset_url TEXT NOT NULL DEFAULT '',
    size_bytes INTEGER NOT NULL DEFAULT 0,
    error_msg TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (owner, id)
);
CREATE INDEX IF NOT EXISTS idx_activity_history_updated ON activity_history(owner, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_pulse_product_lesson ON study_pulses(owner, product_enid, lesson_enid, created_at);

CREATE TABLE IF NOT EXISTS walk_seen (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    uid TEXT NOT NULL,
    item TEXT NOT NULL,
    UNIQUE(uid,item)
);


-- 空作用域仅用于未启用账号的本地库和旧数据，访客独立于任何登录账号。
CREATE TABLE IF NOT EXISTS learning_account (
    id INTEGER PRIMARY KEY CHECK (id=1),
    scope TEXT NOT NULL
);
INSERT OR IGNORE INTO learning_account VALUES(1,'');

CREATE TABLE IF NOT EXISTS account_article_progress (
    owner TEXT NOT NULL, kind TEXT NOT NULL, enid TEXT NOT NULL,
    is_read INTEGER NOT NULL, listen_position REAL NOT NULL, last_studied_at INTEGER NOT NULL,
    PRIMARY KEY(owner,kind,enid)
);
CREATE TABLE IF NOT EXISTS account_product_progress (
    owner TEXT NOT NULL, enid TEXT NOT NULL, last_studied_at INTEGER NOT NULL, progress INTEGER NOT NULL,
    is_pinned INTEGER NOT NULL DEFAULT 0, custom_group TEXT NOT NULL DEFAULT '',
    PRIMARY KEY(owner,enid)
);
