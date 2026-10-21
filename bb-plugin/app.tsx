import { useRef } from "react";
import {
  definePluginApp,
  useBbContext,
  useRealtime,
  useRpc,
  useSidebarSplitLayout,
} from "@get-bb/plugin-sdk/app";
import type { rpcContract } from "./server";

// Mounted once per bb window. Renders nothing; answers focus queries with the
// thread this window shows in its focused pane.
function FocusReporter() {
  const rpc = useRpc<typeof rpcContract>();
  const { threadId: routeThreadId } = useBbContext();
  const split = useSidebarSplitLayout();
  const windowId = useRef(crypto.randomUUID()).current;

  const focusedThreadId = split
    ? (split.panes.find((pane) => pane.isFocused)?.threadId ?? null)
    : routeThreadId;
  const latest = useRef({ threadId: focusedThreadId, split: split !== null });
  latest.current = { threadId: focusedThreadId, split: split !== null };

  useRealtime("focus-query", (payload) => {
    const requestId = (payload as { requestId?: unknown } | null)?.requestId;
    if (typeof requestId !== "string") return;
    void rpc
      .call("focus_report", {
        requestId,
        windowId,
        threadId: latest.current.threadId,
        hasFocus: document.hasFocus(),
        visible: document.visibilityState === "visible",
        split: latest.current.split,
      })
      .catch(() => {});
  });

  return null;
}

export default definePluginApp((app) => {
  app.slots.experimental_appOverlay({
    id: "focus-reporter",
    component: FocusReporter,
  });
});
