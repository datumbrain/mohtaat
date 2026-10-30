<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import Report from "./Report.svelte";
  import { iconFor } from "./checkIcons";
  import { isStale, relTime, type CheckState, type HelperStatus, type SectionInfo } from "./audit";

  export let info: SectionInfo;
  // This check's latest result; null if it has never run.
  export let state: CheckState | null = null;
  export let ignored: Set<string>;
  export let helper: HelperStatus = "unavailable";
  // Only one scan runs at a time; busy is whether this check is in it.
  export let scanning = false;
  export let busy = false;

  const dispatch = createEventDispatcher<{
    scan: { password: boolean };
    setup: number;
    reveal: string;
    review: { id: string; on: boolean };
  }>();

  // Without the helper, an admin check can still run with a password, on request.
  $: offerPassword = info.needsAdmin && helper !== "enabled";
  $: skipped = !!state?.section.skipped;
</script>

<div class="check">
  <header class="head">
    <span class="glyph" aria-hidden="true">
      <svg viewBox="0 0 24 24" width="22" height="22">{#each iconFor(info.id) as d}<path {d} />{/each}</svg>
    </span>
    <div class="text">
      <h1>{info.title}</h1>
      <p class="sub">{info.description}</p>
    </div>
    <div class="acts">
      {#if offerPassword}
        <button class="ghost" disabled={scanning} on:click={() => dispatch("scan", { password: true })} title="macOS asks for an administrator password for this scan">
          Scan with password
        </button>
      {/if}
      <button class="go" disabled={scanning} on:click={() => dispatch("scan", { password: false })}>
        <span class="swap"><span aria-hidden={!(busy)}>Scanning…</span><span aria-hidden={busy}>Scan this check</span></span>
      </button>
    </div>
  </header>

  {#if state}
    <p class="when" class:stale={isStale(state)}>
      Scanned {relTime(state.scannedAt)}{state.admin ? ", with admin rights" : ""}{isStale(state) ? ". Older than a day; scan again for the current state" : ""}.
    </p>
    {#if (skipped || state.section.partial) && offerPassword}
      <p class="note">
        {skipped ? "This check needs admin rights." : "Without admin rights this check sees only part of the picture."}
        {#if helper !== "unavailable"}
          <button class="lnk" on:click={() => dispatch("setup", 1)}>Set up the admin helper</button> so it never asks, or scan once with your password.
        {:else}
          Scan once with your password.
        {/if}
      </p>
    {/if}
    <Report embedded states={[state]} {ignored} key={info.id} on:reveal on:review />
  {:else if busy}
    <p class="empty">Scanning…</p>
  {:else}
    <p class="empty">This check hasn't been run yet.</p>
  {/if}
</div>

<style>
  .check { padding: 8px var(--gutter) 24px; max-width: 1180px; margin: 0 auto; width: 100%; min-height: 100%; display: flex; flex-direction: column; gap: 10px; }
  .head { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; padding: 0 0 2px; }
  .glyph {
    flex: none; display: grid; place-items: center; width: 42px; height: 42px; border-radius: 10px;
    background: var(--card-sunken); color: var(--ink);
  }
  .glyph svg { fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; stroke-linejoin: round; }
  .text { flex: 1 1 280px; min-width: 0; }
  h1 { margin: 0; font-size: 28px; line-height: 1.1; }
  .sub { margin: 3px 0 0; color: var(--ink-soft); max-width: 60ch; }
  .acts { flex: none; display: flex; align-items: center; gap: 8px; }

  .go {
    padding: 5px 13px; border-radius: 6px; font-weight: 600; font-size: 12.5px;
    background: var(--accent); color: var(--accent-ink); white-space: nowrap;
  }
  .go:hover:not(:disabled) { opacity: 0.9; }
  .go:disabled, .ghost:disabled { opacity: 0.45; cursor: default; }
  .ghost {
    padding: 4px 11px; font-size: 12.5px; border-radius: 6px;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .ghost:hover:not(:disabled) { color: var(--ink); border-color: var(--ink-faint); }

  .note { margin: 0; padding: 8px 12px; border-radius: var(--r); font-size: 12.5px; background: var(--card-sunken); color: var(--ink-soft); }
  .lnk { color: var(--ink); font-size: 12.5px; text-decoration: underline; text-underline-offset: 2px; padding: 0; }
  .when { margin: 0; font-size: 12px; color: var(--ink-faint); font-family: var(--mono); }
  .when.stale { color: var(--copy); }
  .empty { margin: 8px 0; color: var(--ink-soft); }
</style>
