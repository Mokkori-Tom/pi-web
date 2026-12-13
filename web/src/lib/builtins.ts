// Execution of pi-web's own /commands (see commands.ts).

import { api } from "./api";
import type { parseBuiltin } from "./commands";
import { rail } from "./rail.svelte";
import { router } from "./router.svelte";
import { session } from "./session.svelte";
import { toasts } from "./toasts.svelte";

// gotoBranch opens the session a fork/clone produced. pi moved the running
// child onto it; the source session's stream was dropped server-side.
export async function gotoBranch(currentId: string, newId: string | undefined): Promise<void> {
  await rail.refresh();
  if (newId && newId !== currentId) router.openSession(newId);
  else session.reopen();
}

// runBuiltin executes a parsed built-in against the open session. Returns
// false when the input should stay in the composer (e.g. missing argument).
export async function runBuiltin(cmd: NonNullable<ReturnType<typeof parseBuiltin>>, id: string): Promise<boolean> {
  switch (cmd.name) {
    case "clone": {
      const resp = await api.clone(id);
      if ((resp.result as { cancelled?: boolean } | undefined)?.cancelled) {
        toasts.show("Clone cancelled by an extension.", "warning");
        return true;
      }
      await gotoBranch(id, resp.id);
      toasts.show("Cloned — the copy runs on freshly loaded AGENTS.md, skills, and extensions.");
      return true;
    }
    case "name":
      if (!cmd.arg) {
        toasts.show("Usage: /name <name>", "warning");
        return false;
      }
      await api.setName(id, cmd.arg);
      await rail.refresh();
      return true;
    case "compact":
      // runs for minutes; progress shows in the feed, so don't hold the composer
      api.compact(id, cmd.arg || undefined).catch((err) => toasts.error(err instanceof Error ? err.message : String(err)));
      return true;
    case "export": {
      const a = document.createElement("a");
      a.href = api.exportUrl(id);
      a.download = "";
      document.body.appendChild(a);
      a.click();
      a.remove();
      return true;
    }
  }
  return false;
}
