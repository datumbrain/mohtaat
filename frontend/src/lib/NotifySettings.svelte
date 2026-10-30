<script lang="ts">
  import { onMount } from "svelte";
  import { NotifySettings as Load, SetNotifySettings } from "../../wailsjs/go/main/App";
  import type { main } from "../../wailsjs/go/models";

  // What Mohtaat notifies about (notify.go). The helper sends every new
  // medium and high finding; these settings decide which become a
  // notification. Each change is saved at once.
  type Level = "high" | "medium" | "off";
  type Settings = { level: Level; checks: boolean; live: boolean; skipReviewed: boolean };

  let s: Settings | null = null;
  let error = "";
  let saving = false;

  onMount(async () => {
    try {
      s = (await Load()) as Settings;
    } catch (e) {
      error = String(e);
    }
  });

  async function save(next: Settings) {
    if (!s || saving) return;
    const before = s;
    s = next;
    saving = true;
    error = "";
    try {
      await SetNotifySettings(next as main.NotifySettings);
    } catch (e) {
      // Put back what is actually saved.
      s = before;
      error = String(e);
    } finally {
      saving = false;
    }
  }

  const levels: { id: Level; label: string }[] = [
    { id: "high", label: "High only" },
    { id: "medium", label: "High and medium" },
    { id: "off", label: "Off" },
  ];
  const levelNote: Record<Level, string> = {
    high: "Only what is likely to matter, such as an unsigned program in a hidden folder or a download piped into a shell.",
    medium: "Also things worth a look that are often harmless, such as an unsigned app or a script run from a temp folder. Expect more of them.",
    off: "No notifications. Findings still show in Mohtaat, marked new.",
  };
</script>

<div class="notify" data-testid="notify-settings">
  <b>What to notify about</b>
  {#if s}
    <div class="seg" role="radiogroup" aria-label="Notification level">
      {#each levels as l}
        <button
          role="radio"
          aria-checked={s.level === l.id}
          class:on={s.level === l.id}
          disabled={saving}
          on:click={() => s && save({ ...s, level: l.id })}>{l.label}</button>
      {/each}
    </div>
    <p class="note">{levelNote[s.level]}</p>
    <div class="opts" class:off={s.level === "off"}>
      <label>
        <input type="checkbox" checked={s.checks} disabled={saving || s.level === "off"} on:change={(e) => s && save({ ...s, checks: e.currentTarget.checked })} />
        <span><b>Background checks</b> New findings from the checks that rerun every few minutes</span>
      </label>
      <label>
        <input type="checkbox" checked={s.live} disabled={saving || s.level === "off"} on:change={(e) => s && save({ ...s, live: e.currentTarget.checked })} />
        <span><b>Live activity</b> Suspicious programs as they start</span>
      </label>
      <label>
        <input type="checkbox" checked={s.skipReviewed} disabled={saving || s.level === "off"} on:change={(e) => s && save({ ...s, skipReviewed: e.currentTarget.checked })} />
        <span><b>Skip findings I know</b> Leave out anything marked <i>I know this one</i></span>
      </label>
    </div>
  {/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
</div>

<style>
  .notify {
    display: flex; flex-direction: column; gap: 8px; padding: 11px 14px;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r);
  }
  .notify > b { font-size: 13px; }
  .seg { display: inline-flex; align-self: flex-start; border: 1px solid var(--rule-strong); border-radius: 6px; overflow: hidden; }
  .seg button { padding: 4px 11px; font-size: 12px; color: var(--ink-soft); }
  .seg button + button { border-left: 1px solid var(--rule-strong); }
  .seg button:hover:not(.on):not(:disabled) { color: var(--ink); background: var(--card-sunken); }
  .seg button.on { background: var(--ink); color: var(--paper); }
  .note { margin: 0; font-size: 12px; color: var(--ink-faint); }
  .opts { display: flex; flex-direction: column; gap: 6px; }
  .opts.off { opacity: 0.5; }
  label { display: flex; align-items: flex-start; gap: 8px; font-size: 12.5px; color: var(--ink-soft); cursor: pointer; }
  label input { margin: 3px 0 0; accent-color: var(--ink); flex: none; }
  label b { color: var(--ink); font-weight: 600; margin-right: 4px; }
  .err { margin: 0; font-size: 12.5px; color: var(--danger); }
</style>
