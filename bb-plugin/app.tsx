import { useRef } from "react";
import {
  definePluginApp,
  useBbContext,
  useRealtime,
  useRpc,
} from "@get-bb/plugin-sdk/app";
import type { rpcContract } from "./server";

// Mounted once per bb window. Renders nothing; answers focus queries with the
// thread this window shows.
function FocusReporter() {
  const rpc = useRpc<typeof rpcContract>();
  const { threadId } = useBbContext();
  const windowId = useRef(crypto.randomUUID()).current;
  const latestThreadId = useRef(threadId);
  latestThreadId.current = threadId;

  useRealtime("focus-query", (payload) => {
    const requestId = (payload as { requestId?: unknown } | null)?.requestId;
    if (typeof requestId !== "string") return;
    void rpc
      .call("focus_report", {
        requestId,
        windowId,
        threadId: latestThreadId.current,
        hasFocus: document.hasFocus(),
        visible: document.visibilityState === "visible",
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
