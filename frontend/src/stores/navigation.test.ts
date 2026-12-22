import { expect, test } from "vitest";
import { useAppStore } from "./app";

test("跨课往返恢复伴读，另开路径截断前进，离开阅读退出专注", () => {
  const s = useAppStore.getState;
  useAppStore.setState({ route: { view: "home" }, past: [], future: [] });
  s().navigate({ view: "lesson", enid: "a", productEnid: "p" });
  s().setCompanionTab("notes");
  s().toggleFocus();
  s().navigate({ view: "lesson", enid: "b", productEnid: "q" });
  s().setCompanionTab("ai");
  s().goBack();
  expect(s().activeCourseEnid).toBe("p");
  expect(s().companionTab).toBe("notes");
  s().goForward();
  expect(s().route.enid).toBe("b");
  s().goBack();
  s().navigate({ view: "home" });
  expect(s().focused).toBe(false);
  expect(s().future).toHaveLength(0);
});
