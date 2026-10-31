<script lang="ts" context="module">
  // What CheckForUpdate found (update.go).
  export type UpdateInfo = {
    current: string;
    latest: string;
    available: boolean;
    dev: boolean;
    released: string;
    size: number;
  };

  export function megabytes(n: number): string {
    return `${(n / 1e6).toFixed(1)} MB`;
  }
</script>

<script lang="ts">
  import { createEventDispatcher, onDestroy, onMount } from "svelte";
  import { CheckForUpdate, DownloadUpdate, Reveal, SetUpdateCheck, UpdateCheck } from "../../wailsjs/go/main/App";
  import { EventsOn } from "../../wailsjs/runtime/runtime";

  // Opened to ask whether to check (on start, while the user has not chosen
  // to always check), to check right away (from the sidebar), or with an
  // update the startup check already found.
  export let start: "ask" | "check" | "found" = "ask";
  export let found: UpdateInfo | null = null;

  // close carries what the last check found, so the sidebar can show that an
  // update is waiting after "Later".
  const dispatch = createEventDispatcher<{ close: UpdateInfo | null }>();

  type Phase = "ask" | "checking" | "result" | "downloading" | "ready" | "error";
  let phase: Phase = start === "found" && found ? "result" : start === "check" ? "checking" : "ask";
  let info: UpdateInfo | null = found;
  let error = "";
  let failed: "check" | "download" = "check";
  let progress = { done: 0, total: 0 };
  let dmg = "";

  // Saved as soon as it changes, like the notification settings.
  let always = false;
  let saving = false;

  async function setAlways(on: boolean) {
    saving = true;
    try {
      await SetUpdateCheck(on);
      always = on;
    } catch (e) {
      error = String(e);
    } finally {
      saving = false;
    }
  }

  async function check() {
    phase = "checking";
    error = "";
    try {
      info = (await CheckForUpdate()) as UpdateInfo;
      phase = "result";
    } catch (e) {
      failed = "check";
      error = String(e);
      phase = "error";
    }
  }

  async function download() {
    phase = "downloading";
    progress = { done: 0, total: info?.size ?? 0 };
    error = "";
    try {
      dmg = await DownloadUpdate();
      phase = "ready";
    } catch (e) {
      failed = "download";
      error = String(e);
      phase = "error";
    }
  }

  const close = () => dispatch("close", info?.available ? info : null);

  function onKeydown(e: KeyboardEvent) {
    if (e.key === "Escape" && phase !== "downloading") close();
  }

  let off: (() => void) | undefined;
  onMount(async () => {
    off = EventsOn("update:progress", (p: { done: number; total: number }) => (progress = p));
    try {
      always = (await UpdateCheck()) === "always";
    } catch {
      // Shown unticked; ticking it saves it.
    }
    if (phase === "checking") check();
  });
  onDestroy(() => off?.());

  $: pct = progress.total ? Math.min(100, Math.round((progress.done / progress.total) * 100)) : 0;
</script>

<svelte:window on:keydown={onKeydown} />

<div class="scrim">
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="upd-title" data-testid="updates">
    {#if phase === "ask"}
      <h2 id="upd-title">Check for updates?</h2>
      <p>Mohtaat can look for a newer version at <span class="mono">download.datumbrain.com</span>. It fetches one small file and sends nothing about this Mac beyond the version you have.</p>
    {:else if phase === "checking"}
      <h2 id="upd-title">Checking for updates</h2>
      <p class="faint">Asking download.datumbrain.com for the newest version.</p>
    {:else if phase === "result" && info}
      {#if info.available}
        <h2 id="upd-title">A new version is out</h2>
        <p><span class="mono">{info.latest}</span> is ready; you have <span class="mono">{info.current}</span>. The download for this Mac is {megabytes(info.size)}. It is checked against its published checksum before it opens.</p>
      {:else if info.dev}
        <h2 id="upd-title">This is a development build</h2>
        <p>The newest release is <span class="mono">{info.latest}</span>. Development builds are not updated from here.</p>
      {:else}
        <h2 id="upd-title">Mohtaat is up to date</h2>
        <p>You have <span class="mono">{info.current}</span>, the newest version.</p>
      {/if}
    {:else if phase === "downloading"}
      <h2 id="upd-title">Downloading the update</h2>
      <div class="bar" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}><span style="width: {pct}%"></span></div>
      <p class="faint mono">{megabytes(progress.done)} of {megabytes(progress.total)}</p>
    {:else if phase === "ready"}
      <h2 id="upd-title">Ready to install</h2>
      <p>The download matched its checksum and is open in Finder.</p>
      <ol>
        <li>Drag <b>Mohtaat</b> onto <b>Applications</b> and choose <b>Replace</b>.</li>
        <li>Quit Mohtaat and open it again from Applications.</li>
      </ol>
      <p class="faint">The admin helper picks up the new version by itself.</p>
    {:else if phase === "error"}
      <h2 id="upd-title">{failed === "check" ? "Could not check for updates" : "The download failed"}</h2>
      <p class="err" role="alert">{error}</p>
    {/if}

    <label class="always">
      <input type="checkbox" checked={always} disabled={saving} on:change={(e) => setAlways(e.currentTarget.checked)} />
      <span>Always check for updates when Mohtaat starts</span>
    </label>

    <div class="acts">
      {#if phase === "ask"}
        <button class="btn" on:click={close}>Not now</button>
        <button class="btn primary" on:click={check}>Check now</button>
      {:else if phase === "checking"}
        <button class="btn" on:click={close}>Cancel</button>
      {:else if phase === "result" && info?.available}
        <button class="btn" on:click={close}>Later</button>
        <button class="btn primary" on:click={download}>Download</button>
      {:else if phase === "downloading"}
        <button class="btn" disabled>Downloading</button>
      {:else if phase === "ready"}
        <button class="btn" on:click={() => Reveal(dmg).catch(() => {})}>Show in Finder</button>
        <button class="btn primary" on:click={close}>Done</button>
      {:else if phase === "error"}
        <button class="btn" on:click={close}>Close</button>
        <button class="btn primary" on:click={failed === "check" ? check : download}>Try again</button>
      {:else}
        <button class="btn primary" on:click={close}>Done</button>
      {/if}
    </div>
  </div>
</div>

<style>
  .scrim {
    position: fixed; inset: 0; z-index: 80; display: grid; place-items: center; padding: 24px;
    background: color-mix(in srgb, var(--paper) 55%, transparent);
    animation: fade 0.15s ease both;
  }
  .dialog {
    width: min(440px, 100%); display: flex; flex-direction: column; gap: 10px; padding: 20px 22px 18px;
    background: var(--card); border: 1px solid var(--rule); border-radius: 12px; box-shadow: var(--shadow);
    animation: rise 0.2s ease both;
  }
  h2 { margin: 0; font-size: 26px; line-height: 1.1; }
  p { margin: 0; font-size: 13px; color: var(--ink-soft); }
  ol { margin: 0; padding-left: 18px; display: flex; flex-direction: column; gap: 3px; font-size: 13px; color: var(--ink-soft); }
  ol b { color: var(--ink); }
  .faint { color: var(--ink-faint); font-size: 12.5px; }
  .mono { font-family: var(--mono); font-size: 11.5px; color: var(--ink); }
  p.faint.mono { color: var(--ink-faint); }
  .err { color: var(--danger); font-size: 12.5px; word-break: break-word; }

  .bar { height: 6px; border-radius: 99px; background: var(--card-sunken); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--accent); transition: width 0.15s linear; }

  .always {
    display: flex; align-items: center; gap: 8px; margin-top: 4px; padding-top: 12px;
    border-top: 1px solid var(--rule); font-size: 12.5px; color: var(--ink-soft); cursor: pointer;
  }
  .always input { margin: 0; accent-color: var(--ink); flex: none; }

  .acts { display: flex; justify-content: flex-end; gap: 8px; margin-top: 2px; }
  .btn { padding: 6px 14px; border-radius: 6px; font-size: 13px; font-weight: 550; border: 1px solid var(--rule-strong); color: var(--ink-soft); }
  .btn:not(.primary):hover:not(:disabled) { color: var(--ink); border-color: var(--ink-faint); }
  .btn:disabled { opacity: 0.5; cursor: default; }
  .btn.primary { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); }
  .btn.primary:hover:not(:disabled) { opacity: 0.9; }

  @keyframes fade { from { opacity: 0; } }
</style>
