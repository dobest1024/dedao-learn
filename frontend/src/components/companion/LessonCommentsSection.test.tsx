// @vitest-environment happy-dom
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, type Comment, type CommentPage, type CommentReplyPage } from "../../api/client";
import { useAppStore } from "../../stores/app";
import { CommentAvatar, formatCommentDate, LessonCommentsSection } from "./LessonCommentsSection";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;

function mkComment(overrides: Partial<Comment> = {}): Comment {
  return {
    id: "cm_1",
    author: "林知秋",
    avatar: "/api/img?u=https%3A%2F%2Fimg.test%2Fa.jpg",
    authorUid: "u_lin",
    authorTag: "得到同学",
    isV: true,
    follow: 0,
    content: "这一讲对机会成本的剖析很透彻。",
    images: [],
    likes: 10,
    isLiked: false,
    replyCount: 0,
    reply: "",
    replyAuthor: "",
    createTime: Math.floor(Date.now() / 1000) - 3600,
    isElite: true,
    isMine: false,
    isPrivate: false,
    ...overrides,
  };
}

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

describe("LessonCommentsSection", () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
    useAppStore.setState({
      user: { uidHazy: "u_me", nickname: "细品同学", avatar: "", todayStudyTime: 0, studySerialDays: 1 },
      toasts: [],
    });
  });

  afterEach(() => {
    act(() => {
      root.unmount();
    });
    container.remove();
    vi.restoreAllMocks();
  });

  it("switching accounts clears drafts, confirmations and reloads personal comments", async () => {
    vi.spyOn(api, "comments").mockResolvedValue({ list: [], tab: "elite", hasMore: false, canPost: true });
    const mine = vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });
    await act(async () => {
      root.render(<LessonCommentsSection kind="course" enid="l_1" productTitle="课" lessonTitle="讲" active onSaveQuote={() => {}} onOpenPoster={() => {}} />);
    });
    const input = () => container.querySelector<HTMLTextAreaElement>('[data-testid="comment-textarea"]')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(input(), "私有草稿");
      input().dispatchEvent(new Event("input", { bubbles: true }));
    });
    await act(async () => container.querySelector<HTMLButtonElement>('[data-testid="comment-publish-btn"]')!.click());
    expect(document.querySelector('[data-testid="publish-confirm-text"]')).not.toBeNull();
    await act(async () => useAppStore.setState({ user: { ...useAppStore.getState().user!, uidHazy: "other" } }));
    expect(input().value).toBe("");
    expect(document.querySelector('[data-testid="publish-confirm-text"]')).toBeNull();
    expect(mine).toHaveBeenCalledTimes(2);
  });

  it("formats dates: MM-DD for current year and YYYY-MM-DD for past years", () => {
    const refNow = new Date(2026, 11, 16); // 2026-12-16
    const thisYearTs = Math.floor(new Date(2026, 4, 8).getTime() / 1000);
    const pastYearTs = Math.floor(new Date(2025, 10, 26).getTime() / 1000);
    expect(formatCommentDate(thisYearTs, refNow)).toBe("05-08");
    expect(formatCommentDate(pastYearTs, refNow)).toBe("2025-11-26");
  });

  it("renders avatar image and falls back to initial on image load error", async () => {
    await act(async () => {
      root.render(<CommentAvatar src="/api/img?u=bad" name="林知秋" testId="av" />);
    });
    const img = container.querySelector('[data-testid="av"]') as HTMLImageElement | null;
    expect(img).not.toBeNull();
    expect(img!.getAttribute("src")).toContain("/api/img?u=bad");

    await act(async () => {
      img!.dispatchEvent(new Event("error"));
    });

    expect(container.querySelector('[data-testid="av"]')).toBeNull();
    const fallback = container.querySelector('[data-testid="av-fallback"]');
    expect(fallback?.textContent).toBe("林");
  });

  it("passes tab, sort, and onlyReplied params when switching tabs and filters", async () => {
    const commentsSpy = vi.spyOn(api, "comments").mockResolvedValue({
      list: [mkComment()],
      total: 12,
      hasMore: false,
      tab: "elite",
      canPost: true,
    } as CommentPage);
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="course"
          enid="l_1"
          productTitle="经济学课"
          lessonTitle="第1讲"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    expect(commentsSpy).toHaveBeenLastCalledWith("course", "l_1", {
      tab: "elite",
      sort: "like",
      onlyReplied: false,
      page: 1,
      refresh: undefined,
    });

    // 切换到「全部」
    const allTab = container.querySelector('[data-testid="comments-tab-all"]') as HTMLButtonElement;
    await act(async () => {
      allTab.click();
    });
    await flush();

    expect(commentsSpy).toHaveBeenLastCalledWith("course", "l_1", {
      tab: "all",
      sort: "like",
      onlyReplied: false,
      page: 1,
      refresh: undefined,
    });

    // 打开筛选 -> 最新发布
    const filterBtn = container.querySelector('[data-testid="comments-filter-btn"]') as HTMLButtonElement;
    await act(async () => {
      filterBtn.click();
    });
    const sortCreateBtn = document.body.querySelector('[data-testid="comments-sort-create"]') as HTMLButtonElement;
    expect(sortCreateBtn).not.toBeNull();
    await act(async () => {
      sortCreateBtn.click();
    });
    await flush();

    expect(commentsSpy).toHaveBeenLastCalledWith("course", "l_1", {
      tab: "all",
      sort: "create",
      onlyReplied: false,
      page: 1,
      refresh: undefined,
    });

    // 重新打开筛选 -> 只看作者回复
    await act(async () => {
      filterBtn.click();
    });
    const onlyRepliedInput = document.body.querySelector(
      '[data-testid="comments-only-replied-toggle"] input',
    ) as HTMLInputElement;
    await act(async () => {
      onlyRepliedInput.click();
    });
    await flush();

    expect(commentsSpy).toHaveBeenLastCalledWith("course", "l_1", {
      tab: "all",
      sort: "create",
      onlyReplied: true,
      page: 1,
      refresh: undefined,
    });
  });

  it("hides composer and shows postHint when canPost is false", async () => {
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [mkComment()],
      total: 1,
      hasMore: false,
      tab: "elite",
      canPost: false,
      postHint: "登录后可发表评论",
    });
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="course"
          enid="l_2"
          productTitle="经济学课"
          lessonTitle="第2讲"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    expect(container.querySelector('[data-testid="comment-composer"]')).toBeNull();
    expect(container.querySelector('[data-testid="comment-post-hint"]')?.textContent).toContain("登录后可发表评论");
  });

  it("requires confirmation before posting; cancel does not send, confirm posts and prepends", async () => {
    const existing = mkComment({ id: "cm_old", author: "旧同学" });
    const created = mkComment({
      id: "cm_created",
      author: "细品同学",
      content: "这是一条新留言",
      isMine: true,
      isElite: false,
    });
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [existing],
      total: 1,
      hasMore: false,
      tab: "elite",
      canPost: true,
    });
    const mySpy = vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });
    const createSpy = vi.spyOn(api, "createComment").mockResolvedValue(created);

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="course"
          enid="l_3"
          productTitle="经济学课"
          lessonTitle="第3讲"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    const textarea = container.querySelector('[data-testid="comment-textarea"]') as HTMLTextAreaElement;
    const publishBtn = container.querySelector('[data-testid="comment-publish-btn"]') as HTMLButtonElement;
    expect(publishBtn.disabled).toBe(true);

    // 输入内容
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(textarea, "这是一条新留言");
      textarea.dispatchEvent(new Event("input", { bubbles: true }));
    });

    expect(publishBtn.disabled).toBe(false);

    // 点发布 -> 仅弹确认框，不发请求
    await act(async () => {
      publishBtn.click();
    });
    expect(createSpy).not.toHaveBeenCalled();
    expect(document.body.querySelector('[data-testid="publish-confirm-text"]')?.textContent).toContain(
      "将以 细品同学 的身份公开发表到得到，确定发送？",
    );

    // 点取消 -> 仍不发请求
    const cancelBtn = document.body.querySelector('[data-testid="publish-cancel-btn"]') as HTMLButtonElement;
    await act(async () => {
      cancelBtn.click();
    });
    expect(createSpy).not.toHaveBeenCalled();

    // 再次点发布 -> 点确认发送
    await act(async () => {
      publishBtn.click();
    });
    const confirmBtn = document.body.querySelector('[data-testid="publish-confirm-btn"]') as HTMLButtonElement;
    await act(async () => {
      confirmBtn.click();
    });
    await flush();

    expect(createSpy).toHaveBeenCalledTimes(1);
    expect(createSpy).toHaveBeenCalledWith("l_3", {
      content: "这是一条新留言",
      public: true,
      topicId: undefined,
    }, "u_me", "course");
    // 成功后刷新我的留言，并切到「全部」把新留言置顶
    expect(mySpy.mock.calls.length).toBeGreaterThanOrEqual(2);
    const firstCard = container.querySelector('[data-testid^="comment-card-list-"]');
    expect(firstCard?.getAttribute("data-testid")).toBe("comment-card-list-cm_created");
  });

  it("optimistically toggles like and rolls back on failure", async () => {
    const c = mkComment({ id: "cm_like", likes: 15, isLiked: false });
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [c],
      total: 1,
      hasMore: false,
      tab: "elite",
      canPost: true,
    });
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });

    let rejectLike!: (err: Error) => void;
    const likeSpy = vi.spyOn(api, "likeComment").mockImplementation(
      () =>
        new Promise((_, reject) => {
          rejectLike = reject;
        }),
    );

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="course"
          enid="l_4"
          productTitle="经济学课"
          lessonTitle="第4讲"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    const likeBtn = container.querySelector('[data-testid="comment-like-btn-cm_like"]') as HTMLButtonElement;
    const likeCount = container.querySelector('[data-testid="comment-like-count-cm_like"]')!;
    expect(likeCount.textContent).toBe("15");

    // 点击后立刻乐观更新为 16
    await act(async () => {
      likeBtn.click();
    });
    expect(likeCount.textContent).toBe("16");
    expect(likeSpy).toHaveBeenCalledWith("cm_like", true, "u_me");

    // 接口失败 -> 回滚为 15 并 toast
    await act(async () => {
      rejectLike(new Error("网络异常"));
      await Promise.resolve();
    });
    await flush();

    expect(likeCount.textContent).toBe("15");
    expect(useAppStore.getState().toasts.some((t) => t.kind === "error")).toBe(true);
  });

  it("requires confirmation before deleting own comment", async () => {
    const mine = mkComment({ id: "cm_mine", author: "细品同学", isMine: true, content: "我的留言" });
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [mine],
      total: 1,
      hasMore: false,
      tab: "all",
      canPost: true,
    });
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [mine] });
    const delSpy = vi.spyOn(api, "deleteComment").mockResolvedValue({ deleted: true });

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="course"
          enid="l_5"
          productTitle="经济学课"
          lessonTitle="第5讲"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    // 打开更多菜单 -> 点删除
    const moreBtn = container.querySelector('[data-testid="comment-more-btn-cm_mine"]') as HTMLButtonElement;
    await act(async () => {
      moreBtn.click();
    });
    const delAction = document.body.querySelector('[data-testid="comment-delete-action-cm_mine"]') as HTMLButtonElement;
    await act(async () => {
      delAction.click();
    });

    // 弹确认框，尚未调用 API
    expect(delSpy).not.toHaveBeenCalled();
    expect(document.body.querySelector('[data-testid="delete-confirm-text"]')).not.toBeNull();

    // 点取消不删
    const cancelBtn = document.body.querySelector('[data-testid="delete-cancel-btn"]') as HTMLButtonElement;
    await act(async () => {
      cancelBtn.click();
    });
    expect(delSpy).not.toHaveBeenCalled();

    // 再次打开并确认删除
    await act(async () => {
      moreBtn.click();
    });
    const delAction2 = document.body.querySelector(
      '[data-testid="comment-delete-action-cm_mine"]',
    ) as HTMLButtonElement;
    await act(async () => {
      delAction2.click();
    });
    const confirmBtn = document.body.querySelector('[data-testid="delete-confirm-btn"]') as HTMLButtonElement;
    await act(async () => {
      confirmBtn.click();
    });
    await flush();

    expect(delSpy).toHaveBeenCalledTimes(1);
    expect(delSpy).toHaveBeenCalledWith("cm_mine", { kind: "course", enid: "l_5" }, "u_me");
    expect(container.querySelector('[data-testid="comment-card-list-cm_mine"]')).toBeNull();
  });

  it("renders comment images, opens lightbox preview on click, and closes on Escape", async () => {
    const withImages = mkComment({
      id: "cm_img",
      images: [
        { url: "/api/img?u=pic1", width: 640, height: 420 },
        { url: "/api/img?u=pic2", width: 640, height: 420 },
      ],
      replyCount: 2,
    });
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [withImages],
      total: 1,
      hasMore: false,
      tab: "elite",
      canPost: true,
    });
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });
    const repliesSpy = vi.spyOn(api, "commentReplies").mockResolvedValue({
      list: [
        {
          id: "rp_1",
          author: "苏小禾",
          avatar: "",
          content: "好图，收藏了",
          createTime: Math.floor(Date.now() / 1000),
        },
      ],
      total: 1,
      hasMore: false,
      cursor: "",
    } as CommentReplyPage);

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="course"
          enid="l_6"
          productTitle="经济学课"
          lessonTitle="第6讲"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    const imgGrid = container.querySelector('[data-testid="comment-images-cm_img"]');
    expect(imgGrid?.querySelectorAll("img").length).toBe(2);

    // 点击第一张图打开灯箱
    const firstImgBtn = container.querySelector('[data-testid="comment-image-cm_img-0"]') as HTMLButtonElement;
    await act(async () => {
      firstImgBtn.click();
    });
    expect(container.querySelector('[data-testid="comment-image-lightbox"]')).not.toBeNull();

    // Esc 关闭灯箱
    await act(async () => {
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    });
    expect(container.querySelector('[data-testid="comment-image-lightbox"]')).toBeNull();

    // 展开楼中楼
    const toggleRepliesBtn = container.querySelector(
      '[data-testid="comment-replies-toggle-cm_img"]',
    ) as HTMLButtonElement;
    await act(async () => {
      toggleRepliesBtn.click();
    });
    await flush();

    expect(repliesSpy).toHaveBeenCalledWith("cm_img", "", 20);
    expect(container.querySelector('[data-testid="comment-replies-list-cm_img"]')?.textContent).toContain("好图，收藏了");
  });

  it("allows publishing comments on odob lessons when canPost is true and passes kind='odob'", async () => {
    const created = mkComment({
      id: "cm_odob_1",
      author: "细品同学",
      content: "听完这本收获很大",
      isMine: true,
      isElite: false,
    });
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [],
      total: 0,
      hasMore: false,
      tab: "elite",
      canPost: true,
    });
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });
    const createSpy = vi.spyOn(api, "createComment").mockResolvedValue(created);

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="odob"
          enid="odob_1"
          productTitle="思考，快与慢"
          lessonTitle="《思考，快与慢》精华解读"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    const textarea = container.querySelector('[data-testid="comment-textarea"]') as HTMLTextAreaElement;
    const publishBtn = container.querySelector('[data-testid="comment-publish-btn"]') as HTMLButtonElement;
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(textarea, "听完这本收获很大");
      textarea.dispatchEvent(new Event("input", { bubbles: true }));
    });

    await act(async () => {
      publishBtn.click();
    });
    const confirmBtn = document.body.querySelector('[data-testid="publish-confirm-btn"]') as HTMLButtonElement;
    await act(async () => {
      confirmBtn.click();
    });
    await flush();

    expect(createSpy).toHaveBeenCalledTimes(1);
    expect(createSpy).toHaveBeenCalledWith(
      "odob_1",
      { content: "听完这本收获很大", public: true, topicId: undefined },
      "u_me",
      "odob",
    );
  });

  it("shows odob-specific fallback post hint when canPost is false without postHint", async () => {
    vi.spyOn(api, "comments").mockResolvedValue({
      list: [],
      total: 0,
      hasMore: false,
      tab: "elite",
      canPost: false,
    });
    vi.spyOn(api, "myComments").mockResolvedValue({ list: [] });

    await act(async () => {
      root.render(
        <LessonCommentsSection
          kind="odob"
          enid="odob_2"
          productTitle="原则"
          lessonTitle="《原则》精华解读"
          active
          onSaveQuote={() => {}}
          onOpenPoster={() => {}}
        />,
      );
    });
    await flush();

    expect(container.querySelector('[data-testid="comment-post-hint"]')?.textContent).toBe(
      "仅已购或听书会员可发表评论",
    );
  });
});
