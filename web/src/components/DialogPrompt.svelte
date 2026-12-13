<script lang="ts">
  // An extension's question (select / confirm / input / editor), docked above
  // the composer while pi waits. The first answer from any browser wins; the
  // server broadcasts piweb_ui_resolved so every tab drops it.
  import { api } from "../lib/api";
  import type { DialogRequest } from "../lib/feed";
  import { session } from "../lib/session.svelte";
  import { toasts } from "../lib/toasts.svelte";

  let { dialog }: { dialog: DialogRequest } = $props();

  // seeded once per dialog; the component is keyed by id
  // svelte-ignore state_referenced_locally
  let text = $state(dialog.prefill ?? "");
  let busy = $state(false);
  let now = $state(Date.now());
  $effect(() => {
    if (!dialog.deadline) return;
    const t = setInterval(() => (now = Date.now()), 500);
    return () => clearInterval(t);
  });

  const secondsLeft = $derived(dialog.deadline ? Math.max(0, Math.ceil((dialog.deadline - now) / 1000)) : null);

  $effect(() => {
    // pi auto-resolves at its deadline; nothing more to answer
    if (secondsLeft === 0) drop();
  });

  function drop(): void {
    session.view.dialogs = session.view.dialogs.filter((d) => d.id !== dialog.id);
  }

  async function answer(body: { value?: string; confirmed?: boolean; cancelled?: boolean }): Promise<void> {
    if (busy || !session.id) return;
    busy = true;
    try {
      await api.uiResponse(session.id, { id: dialog.id, ...body });
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      // 409: answered elsewhere, timed out, or cancelled — just close it
      if (!/no longer pending/.test(msg)) toasts.error(msg);
    } finally {
      busy = false;
      drop();
    }
  }

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      answer({ cancelled: true });
    } else if (e.key === "Enter" && dialog.method === "input") {
      e.preventDefault();
      answer({ value: text });
    } else if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && dialog.method === "editor") {
      e.preventDefault();
      answer({ value: text });
    }
  }
</script>

<div class="wrap">
  <div class="dialog" role="dialog" aria-label={dialog.title || "Extension question"}>
    <div class="head">
      <span class="label">extension asks</span>
      {#if secondsLeft !== null}<span class="timer">{secondsLeft}s</span>{/if}
    </div>
    {#if dialog.title}<div class="title">{dialog.title}</div>{/if}
    {#if dialog.message}<pre class="message">{dialog.message}</pre>{/if}

    {#if dialog.method === "select"}
      <div class="options">
        {#each dialog.options as opt (opt)}
          <button type="button" class="opt" disabled={busy} onclick={() => answer({ value: opt })}>{opt}</button>
        {/each}
      </div>
    {:else if dialog.method === "input"}
      <!-- svelte-ignore a11y_autofocus -->
      <input type="text" bind:value={text} placeholder={dialog.placeholder ?? ""} onkeydown={onKey} autofocus />
    {:else if dialog.method === "editor"}
      <!-- svelte-ignore a11y_autofocus -->
      <textarea bind:value={text} rows="6" onkeydown={onKey} autofocus></textarea>
    {/if}

    <div class="actions">
      {#if dialog.method === "confirm"}
        <button type="button" class="opt primary" disabled={busy} onclick={() => answer({ confirmed: true })}>yes</button>
        <button type="button" class="opt" disabled={busy} onclick={() => answer({ confirmed: false })}>no</button>
      {:else if dialog.method === "input" || dialog.method === "editor"}
        <button type="button" class="opt primary" disabled={busy} onclick={() => answer({ value: text })}>ok</button>
      {/if}
      <button type="button" class="opt" disabled={busy} onclick={() => answer({ cancelled: true })}>cancel</button>
    </div>
  </div>
</div>

<style>
  /* same column as the composer below */
  .wrap {
    max-width: var(--measure-wide);
    margin: 0 auto;
    width: 100%;
    padding: 0.65rem 1.25rem 0;
  }
  .dialog {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--border-strong);
    border-left: 2px solid var(--warn);
    border-radius: 0 var(--r-md) var(--r-md) 0;
    background: var(--surface);
  }
  .head {
    display: flex;
    justify-content: space-between;
    font-size: var(--text-xs);
  }
  .label {
    color: var(--warn);
  }
  .timer {
    font-family: var(--font-mono);
    color: var(--ink-faint);
  }
  .title {
    font-size: var(--text-md);
    color: var(--ink);
  }
  .message {
    margin: 0;
    font-size: var(--text-sm);
    white-space: pre-wrap;
    color: var(--ink-muted);
  }
  .options,
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .opt {
    padding: 0.2rem 0.65rem;
    font-size: var(--text-sm);
    color: var(--ink-muted);
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
    background: var(--surface-2);
  }
  .opt:hover:not(:disabled) {
    color: var(--ink);
    border-color: var(--border-strong);
  }
  .opt.primary {
    color: var(--live-ink);
    border-color: var(--live);
  }
  input,
  textarea {
    width: 100%;
    font: inherit;
    font-size: var(--text-md);
    padding: 0.35rem 0.5rem;
    color: var(--ink);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--r-sm);
  }
</style>
