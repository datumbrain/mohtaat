<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { OpenFullDiskAccess } from "../../wailsjs/go/main/App";
  import FindingRow from "./FindingRow.svelte";
  import {
    RANK, bySeverity, flagged, visible, worst,
    type AuditResult, type Finding, type Section,
  } from "./audit";

  export let result: AuditResult;
  export let ignored: Set<string>;
  // Inside a single check's page: no verdict or caveats, and the check opens
  // unfolded even when it found nothing.
  export let embedded = false;

  const dispatch = createEventDispatcher<{
    reveal: string;
    review: { id: string; on: boolean };
    export: void;
    rerun: void;
  }>();

  $: previous = result.previous ? new Set(result.previous) : null;
  const isNew = (f: Finding, prev: Set<string> | null) => !!prev && f.severity !== "info" && !prev.has(f.id);

  $: count = (sev: string) =>
    result.sections.reduce((n, s) => n + visible(s, ignored).filter((f) => f.severity === sev).length, 0);
  $: high = count("high");
  $: medium = count("medium");
  $: low = count("low");

  $: verdict = high
    ? { sev: "high", title: `${high} high-risk ${high === 1 ? "item" : "items"} to review`, text: "These deserve attention first. They may be harmless, but nothing legitimate usually looks like this." }
    : medium
    ? { sev: "medium", title: `${medium} ${medium === 1 ? "item needs" : "items need"} a look`, text: "Nothing is clearly malicious, but these are the kinds of things malware uses. Check that you recognise each one." }
    : low
    ? { sev: "low", title: "Nothing alarming found", text: `${low} minor ${low === 1 ? "note" : "notes"} for awareness.` }
    : { sev: "clean", title: "Looks clean", text: "No suspicious items found by these checks. A clean result is triage, not proof." };

  $: skipped = result.sections.filter((s) => s.skipped);
  $: partial = result.sections.filter((s) => s.partial);
  $: privacyError = result.sections.find((s) => s.id === "privacy")?.error;

  // Narrowing: by severity, by text, and whether informational and reviewed
  // items show. A different audit starts from the full view again.
  type SevFilter = "all" | "high" | "medium" | "low";
  let sevFilter: SevFilter = "all";
  let query = "";
  let showInfo = false;
  let showReviewed = false;
  // Checks folded shut. Clean and skipped checks start folded, so what was
  // flagged is what's in reach.
  let collapsed = new Set<string>();
  let filterFor = "";
  $: if (result.id !== filterFor) {
    filterFor = result.id;
    sevFilter = "all"; query = ""; showInfo = false; showReviewed = false;
    collapsed = embedded ? new Set() : new Set(result.sections.filter((s) => flagged(s, ignored).length === 0).map((s) => s.id));
  }
  function toggleFold(id: string) {
    const next = new Set(collapsed);
    next.has(id) ? next.delete(id) : next.add(id);
    collapsed = next;
  }

  $: sevChips = [
    { sev: "high" as SevFilter, n: high },
    { sev: "medium" as SevFilter, n: medium },
    { sev: "low" as SevFilter, n: low },
  ];

  function itemsFor(s: Section, sev: SevFilter, q: string, info: boolean, reviewed: boolean, ig: Set<string>): Finding[] {
    const needle = q.trim().toLowerCase();
    return (s.findings ?? [])
      .filter((f) => (reviewed || !ig.has(f.id)) && (info || f.severity !== "info"))
      .filter((f) => sev === "all" || f.severity === sev)
      .filter((f) => !needle || f.title.toLowerCase().includes(needle) || (f.detail || "").toLowerCase().includes(needle))
      .slice()
      .sort(bySeverity);
  }

  type Card = { sec: Section; items: Finding[]; state: string; flaggedN: number; infoN: number };
  $: cards = result.sections
    .map((sec): Card => {
      const w = worst(sec, ignored);
      return {
        sec,
        items: itemsFor(sec, sevFilter, query, showInfo, showReviewed, ignored),
        state: sec.skipped ? "skipped" : w === "info" ? "clean" : w,
        flaggedN: flagged(sec, ignored).length,
        infoN: visible(sec, ignored).filter((f) => f.severity === "info").length,
      };
    })
    // A severity or text filter shows only the checks with something matching it.
    .filter((c) => (sevFilter === "all" && !query.trim()) || c.items.length)
    .sort((a, b) => (RANK[b.state as keyof typeof RANK] ?? -1) - (RANK[a.state as keyof typeof RANK] ?? -1));
  $: allFolded = cards.length > 0 && cards.every((c) => collapsed.has(c.sec.id));
</script>

<div class="page" class:embedded>
  {#if !embedded}
  <header class="verdict">
    <div class="verdict-text">
      <span class="tag {verdict.sev}">{verdict.sev}</span>
      <h1>{verdict.title}</h1>
      <p class="sub">{verdict.text}</p>
    </div>
    <div class="verdict-acts">
      <button class="ghost" on:click={() => dispatch("export")}>Export report</button>
      <button class="go" on:click={() => dispatch("rerun")}>Audit again</button>
    </div>
  </header>
  {/if}

  {#if !embedded && (skipped.length || partial.length)}
    <p class="note">
      {#if skipped.length}{skipped.length} {skipped.length === 1 ? "check was" : "checks were"} skipped{/if}{#if skipped.length && partial.length}{" "}and{" "}{/if}{#if partial.length}{partial.length} ran with partial coverage{/if}
      because admin rights were not used. Start a <b>New audit</b> with admin checks for the full picture.
    </p>
  {/if}
  {#if !embedded && privacyError}
    <p class="note">
      {privacyError}
      <button class="lnk" on:click={() => OpenFullDiskAccess()}>Open Full Disk Access settings</button>
    </p>
  {/if}

  <div class="toolbar">
    <div class="chips" role="group" aria-label="Filter by severity">
      <button class="chip" class:on={sevFilter === "all"} on:click={() => (sevFilter = "all")}>
        All <span title="Findings to review across every check">{high + medium + low}</span>
      </button>
      {#each sevChips as { sev, n }}
        {#if n}
          <button class="chip" class:on={sevFilter === sev} on:click={() => (sevFilter = sev)}>
            {sev} <span>{n}</span>
          </button>
        {/if}
      {/each}
    </div>
    <span class="divider" aria-hidden="true"></span>
    <button class="chip" class:on={showInfo} on:click={() => (showInfo = !showInfo)}>Informational</button>
    <button class="chip" class:on={showReviewed} on:click={() => (showReviewed = !showReviewed)}>Reviewed</button>
    <button class="chip plain" on:click={() => (collapsed = allFolded ? new Set() : new Set(cards.map((c) => c.sec.id)))}>
      {allFolded ? "Expand all" : "Collapse all"}
    </button>
    <input class="search" type="search" placeholder="Filter by name, path or detail…" bind:value={query} />
  </div>

  {#if cards.length === 0}<p class="cap-note">Nothing matches this filter.</p>{/if}
  {#each cards as c (c.sec.id)}
    <section class="card">
      <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
      <div class="fhead" on:click={() => toggleFold(c.sec.id)}>
        <button class="fold" aria-expanded={!collapsed.has(c.sec.id)} title={collapsed.has(c.sec.id) ? "Expand" : "Collapse"}>
          <svg class="chev" class:shut={collapsed.has(c.sec.id)} viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M3.5 6l4.5 4.5L12.5 6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>
        </button>
        <span class="fname">{c.sec.title}</span>
        <span class="fcount {c.state}" title={c.infoN ? `${c.infoN} informational ${c.infoN === 1 ? "item" : "items"} hidden. Turn on Informational above to see them.` : ""}>
          {#if c.sec.skipped}needs admin{:else if c.flaggedN}{c.flaggedN} to review{:else}clean{/if}{#if c.sec.partial && !c.sec.skipped} · partial{/if}
        </span>
        <span class="grow"></span>
        <span class="ms">took {(c.sec.durationMs / 1000).toFixed(1)}s</span>
      </div>
      {#if !collapsed.has(c.sec.id)}
        {#if !embedded}<div class="fdesc">{c.sec.description}</div>{/if}
        {#if c.sec.skipped}
          <p class="inline-note">{c.sec.skipped}</p>
        {:else}
          {#if c.sec.partial}<p class="inline-note">Partial results: this check sees more with admin rights.</p>{/if}
          {#if c.sec.error}<p class="inline-note">{c.sec.error}</p>{/if}
          {#if c.items.length}
            <ul class="findings">
              {#each c.items as f (f.id)}
                <FindingRow finding={f} fresh={isNew(f, previous)} reviewed={ignored.has(f.id)} on:reveal on:review />
              {/each}
            </ul>
          {:else}
            <p class="inline-note">
              {c.infoN && !showInfo ? `Nothing flagged. ${c.infoN} informational ${c.infoN === 1 ? "item" : "items"} hidden.` : "Nothing to report here."}
            </p>
          {/if}
          {#if c.sec.raw}
            <details class="raw">
              <summary>Raw output</summary>
              <pre>{c.sec.raw}</pre>
            </details>
          {/if}
        {/if}
      {/if}
    </section>
  {/each}
</div>

<style>
  .page { padding: 10px 18px 24px; display: flex; flex-direction: column; gap: 12px; max-width: 1100px; }

  /* Inside a check's page the parent already sets the margins. */
  .page.embedded { padding: 0; max-width: none; }

  .verdict { display: flex; align-items: flex-end; gap: 20px; flex-wrap: wrap; padding: 6px 2px 4px; animation: rise 0.3s ease both; }
  .verdict-text { flex: 1 1 320px; min-width: 0; display: flex; flex-direction: column; align-items: flex-start; gap: 6px; }
  .verdict h1 { margin: 0; font-size: 32px; line-height: 1.1; }
  .verdict-acts { flex: none; display: flex; align-items: center; gap: 10px; }
  .sub { margin: 0; color: var(--ink-soft); max-width: 60ch; }

  .go {
    padding: 6px 14px; border-radius: 6px; font-weight: 600; font-size: 13px;
    background: var(--accent); color: var(--accent-ink); white-space: nowrap;
  }
  .go:hover { opacity: 0.9; }
  .ghost {
    padding: 5px 11px; font-size: 13px; border-radius: 6px;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .ghost:hover { color: var(--ink); border-color: var(--ink-faint); }

  /* Context and caveats: a sunken wash, no coloured edge. */
  .note {
    margin: 0; padding: 9px 12px; border-radius: var(--r); font-size: 12.5px; line-height: 1.5;
    background: var(--card-sunken); color: var(--ink-soft);
  }
  .note b { color: var(--ink); font-weight: 600; }
  .lnk { color: var(--ink); font-size: 12.5px; text-decoration: underline; text-underline-offset: 2px; padding: 0; margin-left: 4px; }

  .toolbar {
    /* Docked to the bottom of the scroll area like dedup's filter row, so
       search and filters stay in reach while the checks scroll. */
    order: 99; position: sticky; bottom: 0; z-index: 2; display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
    margin: 0 -18px -24px; padding: 8px 18px; background: var(--paper); border-top: 1px solid var(--rule);
  }
  .chips { display: flex; gap: 6px; }
  .divider { width: 1px; height: 16px; background: var(--rule-strong); margin: 0 2px; }
  .chip {
    box-sizing: border-box; height: 24px; padding: 0 10px; border-radius: 6px; font-size: 11.5px; text-transform: capitalize;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .chip.plain { text-transform: none; }
  .chip span { font-family: var(--mono); font-size: 11px; margin-left: 4px; color: var(--ink-faint); }
  .chip:hover { border-color: var(--ink-faint); color: var(--ink); }
  .chip.on { background: var(--ink); border-color: var(--ink); color: var(--paper); }
  .chip.on span { color: var(--paper); opacity: 0.7; }
  .search {
    flex: 1; min-width: 160px; box-sizing: border-box; height: 24px; padding: 0 9px; border-radius: 6px;
    font-size: 12px; font-family: var(--sans); line-height: 1;
    border: 1px solid var(--rule-strong); background: transparent; color: var(--ink-soft); outline: none;
  }
  .search::placeholder { color: var(--ink-faint); }
  .search:hover, .search:focus { border-color: var(--ink-faint); color: var(--ink); }
  .cap-note { margin: 0; font-size: 12px; color: var(--ink-faint); font-family: var(--mono); }

  .card {
    background: var(--card); border: 1px solid var(--rule);
    border-radius: var(--r); box-shadow: var(--shadow); overflow: hidden;
    animation: rise 0.28s ease both;
  }
  .fhead {
    cursor: pointer; user-select: none;
    display: flex; align-items: center; gap: 10px;
    padding: 7px 12px; background: var(--card-sunken);
  }
  .fold { flex: none; width: 24px; height: 24px; margin: -3px 0 -3px -4px; display: grid; place-items: center; border-radius: 5px; color: var(--ink-soft); }
  .fold:hover { background: var(--card); color: var(--ink); }
  .chev { display: block; transition: transform 0.12s; }
  .chev.shut { transform: rotate(-90deg); }
  .fname { font-family: var(--sans); font-size: 12.5px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.06em; line-height: 1.2; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .fcount { font-family: var(--mono); font-size: 11.5px; color: var(--ink-soft); white-space: nowrap; }
  .fcount.high { color: var(--danger); }
  .fcount.medium { color: var(--copy); }
  .fcount.clean, .fcount.skipped { color: var(--ink-faint); }
  .ms { font-family: var(--mono); font-size: 10.5px; color: var(--ink-faint); white-space: nowrap; }
  .grow { flex: 1; }
  .fdesc {
    padding: 4px 12px; border-top: 1px solid var(--rule); border-bottom: 1px solid var(--rule);
    font-size: 12px; color: var(--ink-faint);
  }
  .inline-note { margin: 0; padding: 9px 12px; font-size: 12.5px; color: var(--ink-soft); }
  .inline-note + .inline-note { border-top: 1px solid var(--rule); }
  .findings { list-style: none; margin: 0; padding: 0; }

  .tag {
    flex: none; min-width: 62px; font-family: var(--mono); font-size: 10px; text-transform: uppercase;
    letter-spacing: 0.03em; padding: 2px 6px; border-radius: 4px; white-space: nowrap; text-align: center;
  }
  .verdict .tag { min-width: 0; }
  .tag.high { color: var(--danger); background: var(--danger-bg); }
  .tag.medium { color: var(--copy); background: var(--copy-bg); }
  .tag.low { color: var(--link); background: var(--link-bg); }
  .tag.clean { color: var(--keep); background: var(--keep-bg); }
  .tag.skipped { color: var(--ink-faint); border: 1px dashed var(--rule-strong); padding: 1px 5px; }

  details.raw { border-top: 1px solid var(--rule); padding: 8px 12px; }
  details.raw summary { cursor: pointer; color: var(--ink-soft); font-size: 12px; width: fit-content; }
  details.raw summary:hover { color: var(--ink); }
  details.raw pre {
    font-family: var(--mono); font-size: 11px; line-height: 1.55; white-space: pre-wrap; word-break: break-all;
    background: var(--card-sunken); border-radius: 6px;
    padding: 10px 12px; margin: 8px 0 0; max-height: 360px; overflow: auto; user-select: text;
  }
</style>
