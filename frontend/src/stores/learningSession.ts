import { createContext, useContext, useState } from "react";

import type { HighlightColor, WalkItem, WalkFilter, ChatSourceRef, AiImageArtifact, AiVideoJob } from "../api/client";

export interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  content: string;
  questionForReply?: string;
  selection?: string;
  modelLabel?: string;
  streaming?: boolean;
  sources?: ChatSourceRef[];
  imageArtifact?: AiImageArtifact;
  videoArtifact?: AiVideoJob;
}

// 由按账号挂载的 SipShell 持有，离开页面保留，退出或切账号即释放。
export function createLearningSession() {
  return {
    knowledge: { productFilter: "", colorFilter: "" as HighlightColor | "", query: "", tag: "", scroll: 0 },
    walk: { filter: "all" as WalkFilter, history: [] as WalkItem[], cursor: -1 },
    guideCache: new Map<string, string>(),
    chatCache: new Map<string, ChatTurn[]>(),
    threadIdCache: new Map<string, string>(),
    drafts: new Map<string, { question: string; selection: string }>(),
    positions: new Map<string, { top: number; block?: string; offset?: number }>(),
    library: new Map<
      string,
      {
        query: string;
        groupBy: "none" | "remote" | "custom";
        selectedGroup: string;
        status: "all" | "updating" | "finished";
        scroll: number;
        anchor?: string;
      }
    >(),
  };
}

export const LearningSession = createContext<ReturnType<typeof createLearningSession> | null>(null);

export function useLearningSession() {
  const shared = useContext(LearningSession);
  const [local] = useState(createLearningSession);
  return shared ?? local;
}
