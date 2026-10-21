// Answers Agent Notifications' "is this bb thread the one the user is looking
// at?" for focus-aware notifications (internal/notifier/bb_focus.go).
//
// Only the client knows which thread has focus, so the CLI command asks every
// connected window over realtime and collects their answers through RPC for a
// short window. Nothing is stored, so a crashed window can never leave a stale
// "focused" state behind.
import { randomUUID } from "node:crypto";
import {
  cliCommand,
  defineCli,
  defineRpcContract,
  type BbPluginApi,
} from "@get-bb/plugin-sdk";
import { z } from "zod";

const reportSchema = z
  .object({
    requestId: z.string(),
    windowId: z.string(),
    threadId: z.string().nullable(),
    hasFocus: z.boolean(),
    visible: z.boolean(),
    // Diagnostic only: whether threadId came from a split layout's focused pane.
    split: z.boolean(),
  })
  .strict();
type FocusReport = z.infer<typeof reportSchema>;

export const rpcContract = defineRpcContract({
  focus_report: {
    input: reportSchema,
    output: z.null(),
  },
});

export const FOCUS_QUERY_CHANNEL = "focus-query";

// How long to collect window answers. Local windows answer in a few ms; the
// margin covers remote browser clients.
const COLLECT_MS = 300;

const pending = new Map<string, FocusReport[]>();

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

export default function plugin(bb: BbPluginApi) {
  bb.rpc.register(rpcContract, {
    focus_report(report) {
      pending.get(report.requestId)?.push(report);
      return null;
    },
  });

  bb.cli.register(
    defineCli({
      name: "agent-notifications",
      summary: "Agent Notifications helpers",
      commands: {
        focused: cliCommand({
          summary: "Report whether a thread has focus in any bb window",
          positionals: [
            { name: "thread", description: "Thread id", required: true },
          ],
          options: {
            json: { type: "boolean", description: "Emit JSON" },
          },
          async run(input) {
            const threadId = input.positionals.thread;
            const requestId = randomUUID();
            const started = Date.now();
            const reports: FocusReport[] = [];
            pending.set(requestId, reports);
            try {
              bb.realtime.publish(FOCUS_QUERY_CHANNEL, { requestId });
              await sleep(COLLECT_MS);
            } finally {
              pending.delete(requestId);
            }
            const focused = reports.some(
              (r) => r.hasFocus && r.visible && r.threadId === threadId,
            );
            const result = {
              threadId,
              focused,
              windows: reports.map(({ requestId: _, ...r }) => r),
              elapsedMs: Date.now() - started,
            };
            return {
              exitCode: 0,
              stdout: input.options.json
                ? JSON.stringify(result)
                : focused
                  ? "focused"
                  : "unfocused",
            };
          },
        }),
      },
    }),
  );
}
