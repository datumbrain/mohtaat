<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import Report from "./Report.svelte";
  import { iconFor } from "./checkIcons";
  import type { AuditResult, SectionInfo } from "./audit";

  export let info: SectionInfo;
  // The latest audit that ran this check, cut down to just this check; null
  // if it has never run.
  export let result: AuditResult | null = null;
  export let ignored: Set<string>;
  // Only one audit runs at a time.
  export let scanning = false;

  const dispatch = createEventDispatcher<{ scan: { admin: boolean }; reveal: string; review: { id: string; on: boolean } }>();

  let admin = false;
  $: when = result ? new Date(result.startedAt).toLocaleString([], { dateStyle: "medium", timeStyle: "short" }) : "";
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
      {#if info.needsAdmin}
        <div class="seg" role="group" aria-label="How to run">
          <button class:on={!admin} on:click={() => (admin = false)}>As you</button>
          <button class:on={admin} on:click={() => (admin = true)} title="Sees more, asks for your password">Admin</button>
        </div>
      {/if}
      <button class="go" disabled={scanning} on:click={() => dispatch("scan", { admin })}>
        {result ? "Scan again" : "Scan this check"}
      </button>
    </div>
  </header>

  {#if scanning}<p class="note">An audit is already running. This check can be scanned when it finishes.</p>{/if}

  {#if result}
    <p class="when">Last scanned {when}{result.admin ? ", with admin rights" : ""}.</p>
    <Report embedded {result} {ignored} on:reveal on:review />
  {:else}
    <p class="empty">This check hasn't been run yet. Scan it on its own, without running the rest.</p>
  {/if}
</div>

<style>
  .check { padding: 10px 18px 24px; max-width: 1100px; display: flex; flex-direction: column; gap: 10px; }
  .head { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; padding: 6px 2px 2px; }
  .glyph {
    flex: none; display: grid; place-items: center; width: 42px; height: 42px; border-radius: 10px;
    background: var(--card-sunken); color: var(--ink);
  }
  .glyph svg { fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; stroke-linejoin: round; }
  .text { flex: 1 1 280px; min-width: 0; }
  h1 { margin: 0; font-size: 28px; line-height: 1.1; }
  .sub { margin: 3px 0 0; color: var(--ink-soft); max-width: 60ch; }
  .acts { flex: none; display: flex; align-items: center; gap: 10px; }

  .seg { display: flex; border: 1px solid var(--rule-strong); border-radius: 6px; overflow: hidden; }
  .seg button { padding: 5px 11px; font-size: 12.5px; color: var(--ink-soft); }
  .seg button.on { background: var(--ink); color: var(--paper); }
  .go {
    padding: 6px 14px; border-radius: 6px; font-weight: 600; font-size: 13px;
    background: var(--accent); color: var(--accent-ink); white-space: nowrap;
  }
  .go:hover:not(:disabled) { opacity: 0.9; }
  .go:disabled { opacity: 0.45; cursor: default; }

  .note { margin: 0; padding: 8px 12px; border-radius: var(--r); font-size: 12.5px; background: var(--card-sunken); color: var(--ink-soft); }
  .when { margin: 0; font-size: 12px; color: var(--ink-faint); font-family: var(--mono); }
  .empty { margin: 8px 0; color: var(--ink-soft); }
</style>
