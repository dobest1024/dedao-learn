import { Mic, MicOff } from "lucide-react";
import React from "react";
import { useSpeechInput } from "../../utils/speechInput";

export interface VoiceDictateButtonProps {
  onTranscript: (text: string) => void; // appends to editable draft, NEVER auto-sends
  disabled?: boolean;
  size?: "sm" | "md";
  className?: string;
  title?: string;
}

/**
 * 共享语音口述按钮（A-7）：
 * 复用 Web Speech API（useSpeechInput），点击切换录音开关，终稿文字通过 onTranscript
 * 追加到可编辑草稿，绝不自动发送。宿主不支持语音识别时静默返回 null。
 */
export function VoiceDictateButton({
  onTranscript,
  disabled = false,
  size = "sm",
  className,
  title,
}: VoiceDictateButtonProps): React.ReactElement | null {
  const speech = useSpeechInput({
    onFinal: (text) => {
      if (text) onTranscript(text);
    },
  });

  if (!speech.supported) return null;

  const isMd = size === "md";
  const btnSize = isMd ? 32 : 26;
  const iconSize = isMd ? 15 : 13.5;
  const label = speech.listening ? "停止语音口述" : "语音口述";
  const resolvedTitle = speech.error
    ? speech.error
    : title || (speech.listening ? "正在听写，点击停止" : "语音口述（识别文字仅追加到输入框）");

  return (
    <>
      <style>{`
        @keyframes dd-voice-pulse {
          0%, 100% {
            box-shadow: 0 0 0 0 color-mix(in srgb, var(--accent-dot) 38%, transparent);
          }
          50% {
            box-shadow: 0 0 0 5px color-mix(in srgb, var(--accent-dot) 0%, transparent);
          }
        }
        .dd-voice-btn.is-listening {
          color: var(--accent);
          border-color: var(--accent-dot);
          background: color-mix(in srgb, var(--accent-dot) 12%, var(--paper));
          animation: dd-voice-pulse 1.6s ease-in-out infinite;
        }
      `}</style>
      <button
        type="button"
        data-testid="voice-dictate-btn"
        aria-pressed={speech.listening}
        aria-label={label}
        title={resolvedTitle}
        disabled={disabled}
        className={[
          "dd-voice-btn",
          speech.listening ? "is-listening" : "",
          className || "",
        ]
          .filter(Boolean)
          .join(" ")}
        style={{
          width: btnSize,
          height: btnSize,
          borderRadius: 6,
          border: "1px solid var(--border)",
          background: "var(--paper)",
          color: speech.listening ? "var(--accent)" : "var(--muted)",
          display: "inline-flex",
          alignItems: "center",
          justifyContent: "center",
          flexShrink: 0,
          cursor: disabled ? "not-allowed" : "pointer",
          opacity: disabled ? 0.5 : 1,
          transition: "background-color 140ms ease, color 140ms ease, border-color 140ms ease",
        }}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          if (disabled) return;
          speech.toggle();
        }}
      >
        {speech.listening ? <MicOff size={iconSize} /> : <Mic size={iconSize} />}
      </button>
    </>
  );
}
