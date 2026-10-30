<script lang="ts">
  import { createEventDispatcher, onDestroy } from "svelte";
  import Report from "./Report.svelte";
  import { relTime, statusOf, type CheckState, type HelperStatus, type SectionInfo } from "./audit";

  export let sections: SectionInfo[] = [];
  export let states: Record<string, CheckState> = {};
  export let ignored: Set<string>;
  export let helper: HelperStatus = "unavailable";
  export let scanning = false;

  const dispatch = createEventDispatcher<{
    scan: void;
    password: string[];
    export: void;
    open: string;
    setup: number;
    reveal: string;
    review: { id: string; on: boolean };
  }>();

  // Checks with something to review get a card. The rest fold into a line
  // each: clean, waiting on admin rights, or not scanned yet.
  $: grouped = (() => {
    const cards: CheckState[] = [];
    const clean: SectionInfo[] = [];
    const needsAdmin: SectionInfo[] = [];
    const notScanned: SectionInfo[] = [];
    for (const s of sections) {
      const st = states[s.id];
      const status = statusOf(st, ignored);
      if (status.kind === "review" || (status.kind === "clean" && st.section.error)) cards.push(st);
      else if (status.kind === "clean") clean.push(s);
      else if (status.kind === "needsAdmin") needsAdmin.push(s);
      else notScanned.push(s);
    }
    return { cards, clean, needsAdmin, notScanned };
  })();

  $: total = grouped.cards.reduce((n, st) => {
    const status = statusOf(st, ignored);
    return n + (status.kind === "review" ? status.n : 0);
  }, 0);
  $: worstSev = grouped.cards.reduce((w, st) => {
    const status = statusOf(st, ignored);
    const rank = { high: 3, medium: 2, low: 1 } as const;
    return status.kind === "review" && rank[status.sev] > (w ? rank[w] : 0) ? status.sev : w;
  }, null as "high" | "medium" | "low" | null);

  // The newest scan time across checks: what "scanned" means at the top.
  $: latest = Object.values(states).reduce<string | null>(
    (m, st) => (!m || new Date(st.scannedAt) > new Date(m) ? st.scannedAt : m),
    null,
  );
  $: scannedAny = Object.keys(states).length > 0;

  $: headline = !scannedAny
    ? scanning ? "Scanning this Mac…" : "Not scanned yet"
    : total
    ? `${total} to review`
    : "Looks clean";
  $: blurb = !scannedAny
    ? "Every check runs in the background. Results appear here as each one finishes."
    : worstSev === "high"
    ? "Start with the high-risk items. They may be harmless, but nothing legitimate usually looks like this."
    : worstSev === "medium"
    ? "Nothing is clearly malicious, but these are the kinds of things malware uses. Check that you recognise each one."
    : total
    ? "Minor notes for awareness."
    : "No suspicious items found by these checks. A clean result is triage, not proof.";

  // Ticks the relative times over while the window stays open.
  let now = Date.now();
  const tick = setInterval(() => (now = Date.now()), 30_000);
  onDestroy(() => clearInterval(tick));
</script>

<div class="overview">
  <Report states={grouped.cards} {ignored} key="overview" on:reveal on:review on:open>
    <svelte:fragment slot="head">
      <header class="head">
        <div class="text">
          <h1 class:high={worstSev === "high"} class:medium={worstSev === "medium"}>{headline}</h1>
          <p class="sub">{blurb}</p>
        </div>
        <div class="acts">
          {#if latest}<span class="when" title={new Date(latest).toLocaleString()}>Scanned {relTime(latest, now)}</span>{/if}
          <button class="ghost" disabled={scanning} on:click={() => dispatch("scan")}>{scanning ? "Scanning…" : "Scan all"}</button>
          <button class="ghost" disabled={!scannedAny} on:click={() => dispatch("export")}>Export</button>
        </div>
      </header>

      {#if grouped.needsAdmin.length && helper !== "enabled"}
        <p class="banner">
          <span>
            {grouped.needsAdmin.length} {grouped.needsAdmin.length === 1 ? "check needs" : "checks need"} admin rights:
            {grouped.needsAdmin.map((s) => s.title).join(", ")}.
          </span>
          <span class="banner-acts">
            {#if helper !== "unavailable"}
              <button class="lnk" on:click={() => dispatch("setup", 1)}>Set up the admin helper</button>
              <span class="sep">or</span>
            {/if}
            <button class="lnk" disabled={scanning} on:click={() => dispatch("password", grouped.needsAdmin.map((s) => s.id))}>scan them with your password</button>
          </span>
        </p>
      {/if}
    </svelte:fragment>

    {#if grouped.clean.length || grouped.notScanned.length || (grouped.needsAdmin.length && helper === "enabled")}
      <div class="folds">
        {#if grouped.clean.length}
          <p class="fold"><span class="k clean">Clean</span>
            {#each grouped.clean as s, i}<button class="name" on:click={() => dispatch("open", s.id)}>{s.title}</button>{i < grouped.clean.length - 1 ? ", " : ""}{/each}
          </p>
        {/if}
        {#if grouped.needsAdmin.length && helper === "enabled"}
          <p class="fold"><span class="k">Needs admin</span>
            {#each grouped.needsAdmin as s, i}<button class="name" on:click={() => dispatch("open", s.id)}>{s.title}</button>{i < grouped.needsAdmin.length - 1 ? ", " : ""}{/each}
          </p>
        {/if}
        {#if grouped.notScanned.length}
          <p class="fold"><span class="k">{scanning ? "Scanning" : "Not scanned"}</span>
            {#each grouped.notScanned as s, i}<button class="name" on:click={() => dispatch("open", s.id)}>{s.title}</button>{i < grouped.notScanned.length - 1 ? ", " : ""}{/each}
          </p>
        {/if}
      </div>
    {/if}
  </Report>
</div>

<style>
  .head { display: flex; align-items: flex-end; gap: 20px; flex-wrap: wrap; padding: 6px 2px 4px; animation: rise 0.3s ease both; }
  .text { flex: 1 1 320px; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  h1 { margin: 0; font-size: 32px; line-height: 1.1; }
  h1.high { color: var(--danger); }
  h1.medium { color: var(--copy); }
  .sub { margin: 0; color: var(--ink-soft); max-width: 60ch; }
  .acts { flex: none; display: flex; align-items: center; gap: 8px; }
  .when { font-family: var(--mono); font-size: 11.5px; color: var(--ink-faint); margin-right: 4px; white-space: nowrap; }

  .ghost {
    padding: 4px 11px; font-size: 12.5px; border-radius: 6px;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .ghost:hover:not(:disabled) { color: var(--ink); border-color: var(--ink-faint); }
  .ghost:disabled { opacity: 0.5; cursor: default; }

  /* A quiet wash, no coloured edge: something is skipped, and here is how
     to stop that. */
  .banner {
    margin: 0; padding: 8px 12px; border-radius: var(--r); font-size: 12.5px; line-height: 1.5;
    background: var(--card-sunken); color: var(--ink-soft);
    display: flex; flex-wrap: wrap; gap: 4px 10px; align-items: baseline;
  }
  .banner-acts { display: inline-flex; gap: 6px; align-items: baseline; }
  .sep { color: var(--ink-faint); }
  .lnk { color: var(--ink); font-size: 12.5px; text-decoration: underline; text-underline-offset: 2px; padding: 0; }
  .lnk:disabled { opacity: 0.5; cursor: default; }

  .folds { display: flex; flex-direction: column; gap: 4px; padding: 2px 2px 8px; }
  .fold { margin: 0; font-size: 12.5px; color: var(--ink-soft); line-height: 1.6; }
  .k {
    display: inline-block; min-width: 92px; margin-right: 6px;
    font-family: var(--mono); font-size: 10.5px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--ink-faint);
  }
  .k.clean { color: var(--keep); }
  .name { padding: 0; color: var(--ink-soft); font-size: 12.5px; }
  .name:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 2px; }
</style>
