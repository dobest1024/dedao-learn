import {
  BookmarkPlus,
  BookOpen,
  Copy,
  Loader2,
  RefreshCw,
  Search,
  Sparkles,
} from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, imgUrl, type EbookNote, type Product } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { Splitter } from "../common";
import { citation } from "../reader/offsets";
import "./ebook.css";

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {}
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

/**
 * 原生双栏电子书架（Sip DESIGN.md §书架 · 原生双栏）：
 * - 左栏：已购电子书网格（api.library('ebook')），点封面直达在线阅读，点书卡/书名查看书摘，仅选中书籍描边
 * - 右栏：可拖拽分隔线（双击还原）+ 选中书云端书摘列表（想法与原文分开排版，支持复制/做海报/收金句）
 */
export function EbookShelf() {
  const route = useAppStore((s) => s.route);
  const navigate = useAppStore((s) => s.navigate);
  const refreshLibraryCounts = useAppStore((s) => s.refreshLibraryCounts);
  const openPoster = useAppStore((s) => s.openPoster);
  const bumpHighlights = useAppStore((s) => s.bumpHighlights);
  const toast = useAppStore((s) => s.toast);

  const [books, setBooks] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [keyword, setKeyword] = useState("");
  const [selectedEnid, setSelectedEnid] = useState<string>(route.enid || "");
  const selectedEnidRef = useRef<string>(selectedEnid);
  selectedEnidRef.current = selectedEnid;

  const [notes, setNotes] = useState<EbookNote[]>([]);
  const [notesLoading, setNotesLoading] = useState(false);
  const [notesWidth, setNotesWidth] = useState(380);

  const loadBooks = useCallback(
    async (refresh = false) => {
      if (refresh) setSyncing(true);
      else setLoading(true);
      setError(null);
      try {
        const list = (await api.library("ebook", refresh)) || [];
        setBooks(list);
        const curSelected = selectedEnidRef.current;
        const resolvedSelected =
          curSelected && list.some((b) => b.enid === curSelected)
            ? curSelected
            : route.enid && list.some((b) => b.enid === route.enid)
              ? route.enid
              : list[0]?.enid || "";
        selectedEnidRef.current = resolvedSelected;
        setSelectedEnid(resolvedSelected);
        if (refresh) {
          await refreshLibraryCounts(true);
          if (resolvedSelected) {
            const freshNotes = await api.ebookNotes(resolvedSelected, true).catch(() => null);
            if (freshNotes) setNotes(freshNotes);
          }
          toast(`已同步 ${list.length} 本电子书`, "success");
        }
      } catch (e) {
        setError((e as Error).message || "加载电子书架失败");
      } finally {
        setLoading(false);
        setSyncing(false);
      }
    },
    [route.enid, refreshLibraryCounts, toast],
  );

  useEffect(() => {
    void loadBooks(false);
  }, [loadBooks]);

  // 选中书籍变化时拉取云端书摘
  useEffect(() => {
    if (!selectedEnid) {
      setNotes([]);
      return;
    }
    let cancelled = false;
    setNotesLoading(true);
    api
      .ebookNotes(selectedEnid)
      .then((res) => {
        if (!cancelled) setNotes(res || []);
      })
      .catch(() => {
        if (!cancelled) setNotes([]);
      })
      .finally(() => {
        if (!cancelled) setNotesLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedEnid]);

  const filteredBooks = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return books;
    return books.filter(
      (b) => b.title.toLowerCase().includes(q) || (b.author || "").toLowerCase().includes(q),
    );
  }, [books, keyword]);

  const selectedBook = useMemo(
    () => books.find((b) => b.enid === selectedEnid) || filteredBooks[0] || null,
    [books, filteredBooks, selectedEnid],
  );

  const handleCollectNote = async (book: Product, n: EbookNote) => {
    try {
      await api.createHighlight({
        productEnid: book.enid,
        productTitle: book.title,
        lessonEnid: book.enid,
        lessonKind: "course",
        lessonTitle: n.chapterTitle || "电子书摘",
        author: book.author,
        blockIndex: 0,
        startOffset: 0,
        endOffset: 0,
        text: n.text,
        note: n.note || "",
        audioTime: -1,
        color: "amber",
        isQuote: true,
      });
      bumpHighlights();
      toast("已收录至本地金句本", "success");
    } catch (e) {
      toast((e as Error).message || "收录失败", "error");
    }
  };

  return (
    <div className="dd-ebook-shelf" data-testid="ebook-shelf">
      {/* 左主栏：书架网格 */}
      <div className="dd-ebook-main">
        <header className="sip-topbar wails-drag">
          <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
            <span style={{ fontSize: 14, fontWeight: 600 }}>电子书架</span>
            <span style={{ fontSize: 12, color: "var(--muted)" }}>
              {books.length > 0 ? `共 ${books.length} 本` : ""}
            </span>
          </div>

          <div style={{ display: "flex", alignItems: "center", gap: 8 }} className="wails-no-drag">
            <div style={{ position: "relative", display: "flex", alignItems: "center" }}>
              <Search
                size={13}
                style={{ position: "absolute", left: 9, color: "var(--muted)", pointerEvents: "none" }}
              />
              <input
                type="search"
                className="sip-input"
                style={{ width: 180, height: 28, paddingLeft: 28 }}
                placeholder="筛选书名或作者…"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
              />
            </div>

            <button
              type="button"
              className="sip-btn sip-btn--secondary"
              disabled={syncing}
              onClick={() => void loadBooks(true)}
              title="从得到云端刷新电子书列表"
            >
              <RefreshCw
                size={13}
                style={syncing ? { animation: "sip-spin 0.9s linear infinite" } : undefined}
              />
              <span>同步书架</span>
            </button>
          </div>
        </header>

        <div className="dd-ebook-grid-scroll">
          {loading ? (
            <div className="dd-state-box">
              <Loader2 size={20} style={{ animation: "sip-spin 0.9s linear infinite" }} />
              <span>正在整理电子书架…</span>
            </div>
          ) : error ? (
            <div className="dd-state-box">
              <span>{error}</span>
              <button
                type="button"
                className="sip-btn sip-btn--secondary"
                onClick={() => void loadBooks(true)}
              >
                重试
              </button>
            </div>
          ) : filteredBooks.length === 0 ? (
            <div className="dd-state-box">
              <span>{keyword ? "没有匹配的电子书" : "尚未同步到已购电子书"}</span>
            </div>
          ) : (
            <div className="dd-ebook-grid">
              {filteredBooks.map((book) => {
                const selected = selectedBook?.enid === book.enid;
                const coverSrc = imgUrl(book.cover);
                return (
                  <div
                    key={book.enid}
                    role="button"
                    tabIndex={0}
                    data-testid={`ebook-card-${book.enid}`}
                    className={`dd-book-card ${selected ? "is-selected" : ""}`}
                    onClick={() => setSelectedEnid(book.enid)}
                    onDoubleClick={() => navigate({ view: "ebookReader", enid: book.enid })}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") navigate({ view: "ebookReader", enid: book.enid });
                    }}
                  >
                    <div
                      className="dd-book-cover-wrap"
                      title="点击封面打开阅读"
                      onClick={(e) => {
                        e.stopPropagation();
                        setSelectedEnid(book.enid);
                        navigate({ view: "ebookReader", enid: book.enid });
                      }}
                    >
                      {coverSrc ? (
                        <img className="dd-book-cover" src={coverSrc} alt={book.title} loading="lazy" />
                      ) : (
                        <div className="dd-book-cover-fallback">{book.title}</div>
                      )}
                    </div>
                    <div className="dd-book-title" title={book.title}>
                      {book.title}
                    </div>
                    <div className="dd-book-sub">
                      <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                        {book.author || "未知作者"}
                      </span>
                      {book.progress > 0 ? <span>{book.progress}%</span> : null}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* 可拖拽分隔线（双击还原 380px） */}
      {selectedBook ? (
        <>
          <Splitter
            value={notesWidth}
            min={280}
            max={540}
            defaultValue={380}
            edge="left"
            onChange={setNotesWidth}
            testId="ebook-notes-splitter"
          />

          {/* 右栏：选中书云端书摘栏 */}
          <aside
            className="dd-ebook-notes-pane"
            style={{ width: notesWidth, minWidth: notesWidth }}
            data-testid="ebook-notes-pane"
          >
            <div className="sip-topbar wails-drag">
              <span style={{ fontSize: 13, fontWeight: 600 }}>
                云端书摘{notes.length > 0 ? ` · ${notes.length}` : ""}
              </span>
              <button
                type="button"
                data-testid="ebook-open-reader"
                className="sip-btn sip-btn--primary sip-btn--sm wails-no-drag"
                onClick={() => navigate({ view: "ebookReader", enid: selectedBook.enid })}
              >
                <BookOpen size={13} /> 打开阅读
              </button>
            </div>

            <div className="dd-ebook-notes-book">
              {selectedBook.cover ? (
                <img
                  className="dd-ebook-mini-cover"
                  src={imgUrl(selectedBook.cover)}
                  alt={selectedBook.title}
                />
              ) : null}
              <div style={{ minWidth: 0, flex: 1 }}>
                <div
                  style={{
                    fontSize: 13.5,
                    fontWeight: 600,
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                    whiteSpace: "nowrap",
                  }}
                >
                  {selectedBook.title}
                </div>
                <div style={{ fontSize: 12, color: "var(--muted)", marginTop: 2 }}>
                  {selectedBook.author}
                  {selectedBook.progress > 0 ? ` · 已读 ${selectedBook.progress}%` : ""}
                </div>
              </div>
            </div>

            <div className="dd-ebook-notes-scroll">
              {notesLoading ? (
                <div className="dd-state-box" style={{ padding: "32px 12px" }}>
                  <Loader2 size={18} style={{ animation: "sip-spin 0.9s linear infinite" }} />
                  <span>正在同步该书云端笔记…</span>
                </div>
              ) : notes.length === 0 ? (
                <div className="dd-state-box" style={{ padding: "32px 12px" }}>
                  <span style={{ fontSize: 12.5 }}>该书暂无得到云端划线书摘</span>
                  <button
                    type="button"
                    className="sip-btn sip-btn--secondary"
                    onClick={() => navigate({ view: "ebookReader", enid: selectedBook.enid })}
                  >
                    <BookOpen size={13} /> 开始在线阅读
                  </button>
                </div>
              ) : (
                notes.map((n, idx) => (
                  <article key={idx} className="dd-ebook-note-item">
                    {n.chapterTitle ? (
                      <div className="dd-ebook-note-chapter">{n.chapterTitle}</div>
                    ) : null}
                    <div
                      className="dd-ebook-note-quote"
                      title="点击复制原文"
                      onClick={async () => {
                        const ok = await copyText(n.text);
                        if (ok) toast("已复制书摘原文", "info");
                      }}
                    >
                      {n.text}
                    </div>
                    {n.note ? <div className="dd-note-thought">{n.note}</div> : null}
                    <div style={{ display: "flex", justifyContent: "flex-end", gap: 4 }}>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={async () => {
                          const text = citation(
                            n.text,
                            selectedBook.title,
                            n.chapterTitle || "",
                            selectedBook.author,
                          );
                          const ok = await copyText(text);
                          toast(ok ? "已带出处复制" : "复制失败", ok ? "success" : "error");
                        }}
                      >
                        <Copy size={12} /> 复制
                      </button>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() =>
                          openPoster({
                            quote: n.text,
                            productTitle: selectedBook.title,
                            lessonTitle: n.chapterTitle,
                            author: selectedBook.author,
                            note: n.note,
                          })
                        }
                      >
                        <Sparkles size={12} /> 海报
                      </button>
                      <button
                        type="button"
                        className="sip-btn sip-btn--ghost sip-btn--sm"
                        onClick={() => void handleCollectNote(selectedBook, n)}
                      >
                        <BookmarkPlus size={12} /> 收金句
                      </button>
                    </div>
                  </article>
                ))
              )}
            </div>
          </aside>
        </>
      ) : null}
    </div>
  );
}
