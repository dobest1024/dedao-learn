import React, { useMemo } from "react";
import { Keyboard } from "lucide-react";
import { isMacPlatform } from "../../utils/platform";
import { Button, Dialog } from "../common";
import "./whatsNew.css";

export interface ShortcutsModalProps {
  open: boolean;
  onClose: () => void;
  /** 可选覆盖平台判断（默认自动检测 macOS / Windows） */
  isMac?: boolean;
}

interface ShortcutRow {
  desc: string;
  /** 每项为一组键帽（若有多组，用 `/` 分隔，如 `J` / `K`） */
  combos: string[][];
}

interface ShortcutGroup {
  title: string;
  items: ShortcutRow[];
}

function buildShortcutGroups(mac: boolean): ShortcutGroup[] {
  const mod = mac ? "⌘" : "Ctrl";
  return [
    {
      title: "全局与检索",
      items: [
        { desc: "打开全局命令与搜索面板", combos: [[mod, "K"]] },
        { desc: "打开快捷键速查", combos: [["?"]] },
        { desc: "关闭当前弹窗或浮层", combos: [["Esc"]] },
      ],
    },
    {
      title: "阅读与专注布局",
      items: [
        { desc: "前进 / 后退", combos: [[mod, "]"], [mod, "["], ["Alt", "→"], ["Alt", "←"]] },
        { desc: "专注阅读 / 退出", combos: [["F"], ["Esc"]] },
        { desc: "收起 / 展开左侧导航栏", combos: [[mod, "B"]] },
        { desc: "上一讲 / 下一讲（或列表上下移动）", combos: [["J"], ["K"]] },
        { desc: "电子书上一页 / 下一页", combos: [["←"], ["→"], ["PageUp"], ["PageDown"]] },
        { desc: "电子书翻页（翻页模式可用 J / K）", combos: [["Space"], ["Shift", "Space"]] },
        { desc: "收起 / 展开右侧 AI 伴读面板", combos: [[mod, "\\"]] },
      ],
    },
    {
      title: "听课音频与笔记",
      items: [
        { desc: "播放 / 暂停当前音频", combos: [["Space"]] },
        { desc: "音频后退 / 快进 15 秒", combos: [["←"], ["→"]] },
        { desc: "提交当前伴读提问", combos: [[mod, "Enter"]] },
      ],
    },
  ];
}

/**
 * 快捷键速查弹窗（按平台自动适配 `⌘` / `Ctrl` 键帽）。
 */
export function ShortcutsModal({ open, onClose, isMac }: ShortcutsModalProps) {
  const mac = isMac ?? isMacPlatform();
  const groups = useMemo(() => buildShortcutGroups(mac), [mac]);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={
        <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
          <Keyboard size={15} style={{ color: "var(--accent)" }} />
          快捷键速查
        </span>
      }
      subtitle={mac ? "已按 macOS 键位适配（⌘）" : "已按 Windows / Linux 键位适配（Ctrl）"}
      width={500}
      footer={
        <>
          <span className="dd-kb-tip">在输入框中打字时单字母快捷键会自动暂停，避免误触</span>
          <Button size="sm" variant="primary" onClick={onClose}>
            知道了
          </Button>
        </>
      }
    >
      <div className="dd-kb-groups" data-testid="shortcuts-modal-body">
        {groups.map((group) => (
          <section key={group.title} className="dd-kb-group">
            <div className="dd-kb-group-head">{group.title}</div>
            {group.items.map((item) => (
              <div key={item.desc} className="dd-kb-row">
                <span className="dd-kb-desc">{item.desc}</span>
                <span className="dd-kb-keys">
                  {item.combos.map((combo, cIdx) => (
                    <React.Fragment key={combo.join("+")}>
                      {cIdx > 0 && <span className="dd-kb-sep">/</span>}
                      {combo.map((k, kIdx) => (
                        <React.Fragment key={`${k}-${kIdx}`}>
                          {kIdx > 0 && !mac && <span className="dd-kb-sep">+</span>}
                          <kbd className="dd-kbd">{k}</kbd>
                        </React.Fragment>
                      ))}
                    </React.Fragment>
                  ))}
                </span>
              </div>
            ))}
          </section>
        ))}
      </div>
    </Dialog>
  );
}
