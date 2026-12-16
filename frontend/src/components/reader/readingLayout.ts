/**
 * 阅读版心有效宽度计算（仅渲染时换算，绝不改写用户保存的 settings.readerWidth）。
 * - 用户选了具体版心（窄版 / 标准 / 宽屏 / 自定义 px）：按所选像素居中显示；
 * - 「全面撑开」(readerWidth === 0)：无论伴读栏是否打开，都真正撑满正文容器（maxWidth: null）。
 */
export interface EffectiveReaderWidth {
  /** 正文舞台最大像素宽度；null 表示不限最大宽度（max-width: none），真正铺满容器 */
  maxWidth: number | null;
  /** 是否处于全面撑开态 */
  isFull: boolean;
  /** 是否因伴读栏打开而被临时收窄（现已不再自动收窄，恒为 false） */
  autoNarrowed: boolean;
}

export function computeEffectiveReaderWidth(
  readerWidth: number,
  _companionOpen = false,
  _fontSize = 18,
): EffectiveReaderWidth {
  if (readerWidth > 0) {
    return { maxWidth: readerWidth, isFull: false, autoNarrowed: false };
  }
  return {
    maxWidth: null,
    isFull: true,
    autoNarrowed: false,
  };
}
