<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import FindingRow from "./FindingRow.svelte";
  import { iconFor } from "./checkIcons";
  import {
    RANK, bySeverity, flagged, isStale, relTime, visible, worst,
    type CheckState, type Finding, type Section,
  } from "./audit";

  // The checks to show, each with its own state: they are scanned at
  // different times, so "new" and the age are per check.
  export let states: CheckState[];
  export let ignored: Set<string>;
  // Inside a single check's page: no descriptions, and the check opens
  // unfolded even when it found nothing.
  export let embedded = false;
  // Filters reset when this changes, e.g. on moving to another check.
  export let key = "";

  const dispatch = createEventDispatcher<{
    reveal: string;
    review: { id: string; on: boolean };
    open: string;
  }>();

  $: sections = states.map((st) => st.section);
  $: stateById = Object.fromEntries(states.map((st) => [st.section.id, st])) as Record<string, CheckState>;
  $: previousById = Object.fromEntries(
    states.map((st) => [st.section.id, st.previous ? new Set(st.previous) : null]),
  ) as Record<string, Set<string> | null>;
  const isNew = (f: Finding, prev: Set<string> | null) => !!prev && f.severity !== "info" && !prev.has(f.id);

  $: count = (sev: string) =>
    sections.reduce((n, s) => n + visible(s, ignored).filter((f) => f.severity === sev).length, 0);
  $: high = count("high");
  $: medium = count("medium");
  $: low = count("low");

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
  let filterFor: string | null = null;
  $: if (key !== filterFor) {
    filterFor = key;
    sevFilter = "all"; query = ""; showInfo = false; showReviewed = false;
    collapsed = embedded ? new Set() : new Set(sections.filter((s) => flagged(s, ignored).length === 0).map((s) => s.id));
  }
  $: filtering = sevFilter !== "all" || !!query.trim();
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
  $: cards = sections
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
  <slot name="head" />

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

  {#if cards.length === 0 && filtering}<p class="cap-note">Nothing matches this filter.</p>{/if}
  {#each cards as c (c.sec.id)}
    <section class="card">
      <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
      <div class="fhead" on:click={() => toggleFold(c.sec.id)}>
        <button class="fold" aria-expanded={!collapsed.has(c.sec.id)} title={collapsed.has(c.sec.id) ? "Expand" : "Collapse"}>
          <svg class="chev" class:shut={collapsed.has(c.sec.id)} viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M3.5 6l4.5 4.5L12.5 6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>
        </button>
        <span class="glyph" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="15" height="15">{#each iconFor(c.sec.id) as d}<path {d} />{/each}</svg>
        </span>
        {#if embedded}
          <span class="fname">{c.sec.title}</span>
        {:else}
          <button class="fname link" on:click|stopPropagation={() => dispatch("open", c.sec.id)} title="Open this check">{c.sec.title}</button>
        {/if}
        <span class="fcount {c.state}" title={c.infoN ? `${c.infoN} informational ${c.infoN === 1 ? "item" : "items"} hidden. Turn on Informational below to see them.` : ""}>
          {#if c.sec.skipped}needs admin{:else if c.flaggedN}{c.flaggedN} to review{:else}clean{/if}
        </span>
        {#if c.sec.partial && !c.sec.skipped}<span class="partial" title="This check sees more with admin rights">partial view</span>{/if}
        <span class="grow"></span>
        {#if stateById[c.sec.id]}
          {@const st = stateById[c.sec.id]}
          <span class="ms" class:stale={isStale(st)} title={new Date(st.scannedAt).toLocaleString()}>
            {isStale(st) ? "stale · " : ""}{relTime(st.scannedAt)}
          </span>
        {/if}
      </div>
      {#if !collapsed.has(c.sec.id)}
        {#if !embedded}<div class="fdesc">{c.sec.description}</div>{/if}
        {#if c.sec.skipped}
          <p class="inline-note">{c.sec.skipped}</p>
        {:else}
          {#if c.sec.error}<p class="inline-note">{c.sec.error}</p>{/if}
          {#if c.items.length}
            <ul class="findings">
              {#each c.items as f (f.id)}
                <FindingRow finding={f} fresh={isNew(f, previousById[c.sec.id])} reviewed={ignored.has(f.id)} on:reveal on:review />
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

  <slot />
</div>

<style>
  /* Centred in a wide window rather than pinned left with empty space on
     one side. */
  /* 8px at the top lines the first heading up with the first row of the
     check list (the top bar plus its 8px of padding). */
  /* Grows to fill its parent, at least the window's height, so the filter
     row (margin-top: auto) sits at the bottom even when there is little to
     show. */
  .page { padding: 8px var(--gutter) 24px; display: flex; flex-direction: column; gap: 12px; width: 100%; max-width: 1180px; margin: 0 auto; flex: 1 0 auto; }

  /* Inside a check's page the parent already sets the margins. */
  .page.embedded { padding: 0; max-width: none; }

  .toolbar {
    /* Docked to the bottom of the scroll area like dedup's filter row, so
       search and filters stay in reach while the checks scroll. */
    order: 99; position: sticky; bottom: 0; z-index: 2; display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
    margin: auto calc(-1 * var(--gutter)) -24px; padding: 8px var(--gutter); background: var(--paper); border-top: 1px solid var(--rule);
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
    padding: 10px 14px; border-bottom: 1px solid var(--rule);
  }
  .fold { flex: none; width: 22px; height: 22px; margin: -3px -4px -3px -6px; display: grid; place-items: center; border-radius: 5px; color: var(--ink-faint); }
  .fold:hover { background: var(--card-sunken); color: var(--ink); }
  .chev { display: block; transition: transform 0.12s; }
  .chev.shut { transform: rotate(-90deg); }
  .glyph {
    flex: none; display: grid; place-items: center; width: 26px; height: 26px; border-radius: 7px;
    background: var(--card-sunken); color: var(--ink-soft);
  }
  .glyph svg { fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
  .fname { font-family: var(--sans); font-size: 14.5px; font-weight: 600; line-height: 1.2; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; color: var(--ink); }
  .fname.link { padding: 0; text-align: left; }
  .fname.link:hover { text-decoration: underline; text-underline-offset: 3px; }
  .fcount { font-size: 12.5px; color: var(--ink-soft); white-space: nowrap; }
  .fcount.high { color: var(--danger); }
  .fcount.medium { color: var(--copy); }
  .fcount.clean, .fcount.skipped { color: var(--ink-faint); }
  .partial {
    font-size: 11px; color: var(--ink-faint); white-space: nowrap;
    padding: 1px 7px; border-radius: 99px; border: 1px solid var(--rule-strong);
  }
  .ms { font-size: 11.5px; color: var(--ink-faint); white-space: nowrap; }
  .ms.stale { color: var(--copy); }
  .grow { flex: 1; }
  .fdesc { padding: 8px 16px 2px; font-size: 12.5px; color: var(--ink-faint); }
  .inline-note { margin: 0; padding: 9px 12px; font-size: 12.5px; color: var(--ink-soft); }
  .inline-note + .inline-note { border-top: 1px solid var(--rule); }
  .findings { list-style: none; margin: 0; padding: 0; }

  details.raw { border-top: 1px solid var(--rule); padding: 8px 12px; }
  details.raw summary { cursor: pointer; color: var(--ink-soft); font-size: 12px; width: fit-content; }
  details.raw summary:hover { color: var(--ink); }
  details.raw pre {
    font-family: var(--mono); font-size: 11px; line-height: 1.55; white-space: pre-wrap; word-break: break-all;
    background: var(--card-sunken); border-radius: 6px;
    padding: 10px 12px; margin: 8px 0 0; max-height: 360px; overflow: auto; user-select: text;
  }
</style>
