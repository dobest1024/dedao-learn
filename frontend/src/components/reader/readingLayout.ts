/**
 * 阅读版心有效宽度计算（仅渲染时换算，绝不改写用户保存的 settings.readerWidth）。
 * - 用户选了具体版心（窄版 / 标准 / 宽屏 / 自定义 px）：原样使用；
 * - 「全面撑开」(readerWidth === 0) 且右侧伴读栏打开：自动收为标准版心约 720px，避免四栏并列时一行过长；
 * - 「全面撑开」且伴读栏关闭：撑开但上限约 40em（按当前字号换算，≈每行 38–40 个汉字）。
 */
export const COMPANION_OPEN_READER_WIDTH = 720;
export const FULL_WIDTH_MAX_EM = 40;

export interface EffectiveReaderWidth {
  /** 正文舞台最大像素宽度 */
  maxWidth: number;
  /** 是否真正处于撑开态（伴读栏关闭 + 全面撑开） */
  isFull: boolean;
  /** 全面撑开因伴读栏打开而被临时收为标准版心 */
  autoNarrowed: boolean;
}

export function computeEffectiveReaderWidth(
  readerWidth: number,
  companionOpen: boolean,
  fontSize: number,
): EffectiveReaderWidth {
  if (readerWidth > 0) {
    return { maxWidth: readerWidth, isFull: false, autoNarrowed: false };
  }
  if (companionOpen) {
    return { maxWidth: COMPANION_OPEN_READER_WIDTH, isFull: false, autoNarrowed: true };
  }
  const fs = Number.isFinite(fontSize) && fontSize > 0 ? fontSize : 18;
  return {
    maxWidth: Math.max(COMPANION_OPEN_READER_WIDTH, Math.round(fs * FULL_WIDTH_MAX_EM)),
    isFull: true,
    autoNarrowed: false,
  };
}
