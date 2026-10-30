<script lang="ts">
  import { createEventDispatcher, onDestroy } from "svelte";
  import Report from "./Report.svelte";
  import { flagged, relTime, statusOf, type CheckState, type HelperStatus, type SectionInfo } from "./audit";

  export let sections: SectionInfo[] = [];
  export let states: Record<string, CheckState> = {};
  export let ignored: Set<string>;
  export let helper: HelperStatus = "unavailable";
  export let scanning = false;
  // The background monitor is keeping these results current.
  export let monitoring = false;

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

  // Findings to review by severity, and which checks they sit in, so the
  // top of the page can say in words what was found and where.
  $: bySev = grouped.cards.reduce(
    (c, st) => {
      for (const f of flagged(st.section, ignored)) c[f.severity as "high" | "medium" | "low"]++;
      return c;
    },
    { high: 0, medium: 0, low: 0 },
  );
  $: where = grouped.cards
    .map((st) => ({ id: st.section.id, title: st.section.title, n: flagged(st.section, ignored).length }))
    .filter((w) => w.n)
    .sort((a, b) => b.n - a.n);
  $: scannedCount = Object.values(states).filter((st) => !st.section.skipped).length;

  const things = (n: number) => (n === 1 ? "1 thing" : `${n} things`);

  $: headline = !scannedAny
    ? scanning ? "Checking this Mac…" : "Not checked yet"
    : worstSev === "high"
    ? `${things(total)} need${total === 1 ? "s" : ""} your attention`
    : worstSev === "medium"
    ? `${things(total)} worth a closer look`
    : total
    ? `Nothing alarming, ${total === 1 ? "1 note" : `${total} notes`} to skim`
    : "Nothing suspicious found";

  // What the severities mean, in the words a person would use.
  $: breakdown = [
    bySev.high && `${bySev.high} ${bySev.high === 1 ? "looks" : "look"} like something malware does and should be checked first`,
    bySev.medium && `${bySev.medium} ${bySev.medium === 1 ? "is a technique" : "are techniques"} malware uses, but legitimate apps use too`,
    bySev.low && `${bySev.low} ${bySev.low === 1 ? "is a minor note" : "are minor notes"}, usually harmless`,
  ].filter(Boolean) as string[];

  $: intro = !scannedAny
    ? "Mohtaat looks in the places malware usually hides: programs that start on their own, open network connections, shell startup files, privacy permissions and more. Results appear here as each check finishes. Nothing on your Mac is changed."
    : `Mohtaat looked in ${scannedCount} places where malware usually hides, such as programs that start on their own, open network connections and shell startup files. Nothing on your Mac was changed.`;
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
          <p class="sub">{intro}</p>
          <p class="when">{#if monitoring}<span class="live" aria-hidden="true"></span>Watching in the background{latest ? ` · last checked ${relTime(latest, now)}` : ""}{:else}{latest ? `Scanned ${relTime(latest, now)}` : "\u00a0"}{/if}</p>
        </div>
        <div class="acts">
          <button class="ghost" disabled={scanning} on:click={() => dispatch("scan")}><span class="swap"><span aria-hidden={!(scanning)}>Scanning…</span><span aria-hidden={scanning}>Scan all</span></span></button>
          <button class="ghost" disabled={!scannedAny} on:click={() => dispatch("export")}>Export</button>
        </div>
      </header>

      {#if total}
        <div class="explain">
          <div class="col">
            <h2>What was found</h2>
            <ul>{#each breakdown as b}<li>{b}.</li>{/each}</ul>
            <p class="where">
              {where.length > 3 ? "Most are in" : total === 1 ? "It is in" : "They are in"}
              {#each where.slice(0, 3) as w, i}<button class="name" on:click={() => dispatch("open", w.id)}>{w.title}</button> ({w.n}){i < Math.min(where.length, 3) - 1 ? (i === Math.min(where.length, 3) - 2 ? " and " : ", ") : "."}{/each}
            </p>
          </div>
          <div class="col">
            <h2>What to do</h2>
            <ol>
              <li>Open each item below. It says in plain words why it was flagged.</li>
              <li>If you recognise it, like an app you installed, press <b>I know this one</b>. It drops off this list and stays off on the next scan.</li>
              <li>If you don't, search its name before deleting anything. A flag is a question, not a verdict.</li>
            </ol>
          </div>
        </div>
      {:else if scannedAny}
        <p class="note">A clean result means none of these checks found anything unusual. It is a quick triage, not an antivirus scan.</p>
      {/if}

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
  .overview { min-height: 100%; display: flex; flex-direction: column; }
  .head { display: flex; align-items: flex-end; gap: 20px; flex-wrap: wrap; padding: 0 0 4px; animation: rise 0.3s ease both; }
  .text { flex: 1 1 320px; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  /* A 30px line box, the height of a check-list row, so the headline sits
     level with "Overview" beside it. */
  h1 { margin: 0; font-size: 32px; line-height: 30px; }
  h1.high { color: var(--danger); }
  h1.medium { color: var(--copy); }
  .sub { margin: 0; color: var(--ink-soft); max-width: 60ch; }
  .acts { flex: none; display: flex; align-items: center; gap: 8px; }
  .when { margin: 2px 0 0; font-size: 12px; color: var(--ink-faint); display: flex; align-items: center; gap: 6px; }
  .live { width: 6px; height: 6px; border-radius: 50%; background: var(--keep); animation: live 2.4s ease-in-out infinite; }
  @keyframes live { 0%, 100% { opacity: 1; } 50% { opacity: 0.35; } }

  .explain {
    display: grid; grid-template-columns: 1fr 1fr; gap: 12px;
    animation: rise 0.3s ease both;
  }
  .col { padding: 12px 16px 14px; background: var(--card); border: 1px solid var(--rule); border-radius: var(--r); }
  .col h2 { margin: 0 0 6px; font-size: 19px; line-height: 1.15; }
  .col ul, .col ol { margin: 0; padding-left: 18px; display: flex; flex-direction: column; gap: 4px; }
  .col li { font-size: 13px; line-height: 1.5; color: var(--ink-soft); }
  .col li b { color: var(--ink); font-weight: 600; }
  .where { margin: 8px 0 0; font-size: 13px; color: var(--ink-soft); }
  .where .name { font-size: 13px; color: var(--ink); text-decoration: underline; text-decoration-color: var(--rule-strong); text-underline-offset: 3px; }
  .note { margin: 0; font-size: 13px; color: var(--ink-soft); }

  @media (max-width: 820px) {
    .explain { grid-template-columns: 1fr; }
  }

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
