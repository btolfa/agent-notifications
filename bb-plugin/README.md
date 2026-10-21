# Agent Notifications bb plugin

Lets Agent Notifications skip a banner for a [bb](https://getbb.app) thread you are already looking at (`notifyOnlyWhenUnfocused`).

```sh
bb plugin install git:github.com/777genius/agent-notifications --subdirectory bb-plugin
```

Reload open bb windows after installing.

`bb agent-notifications focused <thread> [--json]` asks every open bb window, desktop or browser, which thread its focused pane shows and whether the window has focus. It waits 300 ms for answers and prints `focused` when a focused, visible window shows the thread. With `--json` it also lists each window's answer.

Nothing is stored between queries, so a closed or crashed window cannot leave a stale answer behind. See [Click-to-Focus: bb](../docs/CLICK_TO_FOCUS.md#bb).
