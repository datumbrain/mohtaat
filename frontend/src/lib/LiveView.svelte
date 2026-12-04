<script lang="ts">
  import { createEventDispatcher, onDestroy } from "svelte";
  import { everySeconds, liveFlagged, LIVE_CONN_SECONDS, LIVE_EVERY_SECONDS, type HelperProblem, type HelperStatus, type LiveEvent } from "./audit";
  import { problemText } from "./setup";

  // Everything the process watcher reported, oldest first.
  export let events: LiveEvent[] = [];
  export let monitoring = false;
  export let helper: HelperStatus = "unavailable";
  // Why an approved helper is not answering, if it is not.
  export let helperProblem: HelperProblem = "";

  const dispatch = createEventDispatcher<{ setup: number; reveal: string }>();

  // How many rows are drawn at most; the rest are still counted.
  const SHOWN = 400;

  type Filter = "flagged" | "all";
  let filter: Filter = "all";
  let showExits = false;
  let query = "";
  // Paused, the list stays as it was while new events keep being counted.
  let paused: LiveEvent[] | null = null;
  let open = new Set<number>();

  $: source = paused ?? events;
  $: waiting = paused ? events.length - paused.length : 0;
  $: flaggedCount = source.filter(liveFlagged).length;

  // When each process ended, by pid, so its start can say so.
  $: ended = source.reduce((m, e) => (e.kind === "exit" ? m.set(e.pid, e.seq) : m), new Map<number, number>());

  $: q = query.trim().toLowerCase();
  $: rows = source
    .filter((e) => (filter === "flagged" ? liveFlagged(e) : showExits || e.kind !== "exit"))
    .filter((e) => !q || [e.path, e.user, e.args ?? "", e.remote ?? "", e.signer ?? "", String(e.pid)].some((s) => s.toLowerCase().includes(q)))
    .slice(-SHOWN)
    .reverse();

  function togglePause() {
    paused = paused ? null : events.slice();
  }

  function toggle(seq: number) {
    const next = new Set(open);
    next.has(seq) ? next.delete(seq) : next.add(seq);
    open = next;
  }

  const name = (p: string) => p.slice(p.lastIndexOf("/") + 1) || p;
  const dir = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/") + 1) : "");
  const clock = (iso: string) => {
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? "" : d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
  };
  const verb = (e: LiveEvent) =>
    e.kind === "start" ? "started" : e.kind === "exit" ? "exited" : e.listen ? "listening" : "connected";
  const signerText = (s?: string) =>
    !s ? "" : s === "Apple" ? "Apple" : s === "unsigned" ? "Not signed" : s === "broken" ? "Broken signature" : s === "unknown" ? "Could not be read" : s === "ad-hoc" ? "Ad-hoc (no developer)" : s === "signed" ? "Signed" : `Team ${s}`;

  // A clock for the "watching" line.
  let now = Date.now();
  const tick = setInterval(() => (now = Date.now()), 1000);
  onDestroy(() => clearInterval(tick));
  $: last = events.length ? events[events.length - 1] : null;
  $: lastAgo = last ? Math.max(0, Math.round((now - new Date(last.at).getTime()) / 1000)) : null;
</script>

<div class="page">
  <header class="head">
    <div class="text">
      <h1>Live activity</h1>
      <p class="sub">
        Programs as they start, stop and connect, each checked as it arrives: who signed it, where it runs
        from and what its command line does.
      </p>
      <p class="when">
        {#if monitoring}
          <span class="dot" class:still={!!paused} aria-hidden="true"></span>
          {paused ? "Paused" : "Watching"} · looks {everySeconds(LIVE_EVERY_SECONDS)}{lastAgo !== null ? ` · last event ${lastAgo < 5 ? "just now" : `${lastAgo}s ago`}` : ""}
        {:else}
          Not watching
        {/if}
      </p>
    </div>
    {#if monitoring || events.length}
      <div class="acts">
        <button class="ghost" on:click={togglePause}>{paused ? `Resume${waiting ? ` (${waiting} new)` : ""}` : "Pause"}</button>
      </div>
    {/if}
  </header>

  {#if !monitoring && !events.length}
    <div class="empty">
      <h2>Live activity comes from the admin helper</h2>
      <p>
        The helper looks at what runs on this Mac {everySeconds(LIVE_EVERY_SECONDS)}, even while Mohtaat is closed, and
        streams it here.
      </p>
      {#if helper === "requiresApproval"}
        <button class="lnk" on:click={() => dispatch("setup", 1)}>Approve the admin helper</button>
      {:else if helper === "enabled" && helperProblem}
        <p>{problemText[helperProblem]}</p>
        <button class="lnk" on:click={() => dispatch("setup", 1)}>Open the helper step</button>
      {:else if helper === "enabled"}
        <p class="faint">Connecting to the helper…</p>
      {:else}
        <button class="lnk" on:click={() => dispatch("setup", 1)}>Set up the admin helper</button>
      {/if}
    </div>
  {:else}
    <div class="bar">
      <button class="chip" class:on={filter === "all"} on:click={() => (filter = "all")}>Everything<span>{source.filter((e) => showExits || e.kind !== "exit").length}</span></button>
      <button class="chip" class:on={filter === "flagged"} on:click={() => (filter = "flagged")}>Flagged<span>{flaggedCount}</span></button>
      <label class="check"><input type="checkbox" bind:checked={showExits} disabled={filter === "flagged"} /> Show exits</label>
      <input class="search" type="search" placeholder="Filter by name, path, user, address" bind:value={query} spellcheck="false" />
    </div>

    {#if rows.length}
      <ul class="card">
        {#each rows as e (e.seq)}
          {@const isOpen = open.has(e.seq)}
          <li class:exit={e.kind === "exit"}>
            <button class="row" on:click={() => toggle(e.seq)} aria-expanded={isOpen}>
              <span class="t">{clock(e.at)}</span>
              <span class="v {e.kind}">{verb(e)}</span>
              <span class="who">
                <b>{name(e.path)}</b>
                {#if e.kind === "connect"}<span class="remote">{e.listen ? "on " : "to "}{e.remote}</span>{:else}<span class="dir">{dir(e.path)}</span>{/if}
              </span>
              {#if e.kind === "start" && ended.has(e.pid) && (ended.get(e.pid) ?? 0) > e.seq}<span class="ended">ended</span>{/if}
              <span class="user">{e.user}</span>
              {#if e.severity !== "info"}<span class="tag {e.severity}">{e.severity}</span>{:else}<span class="tag none"></span>{/if}
            </button>
            {#if isOpen}
              <div class="detail">
                {#if e.reasons?.length}
                  <ul class="why">{#each e.reasons as r}<li class={e.severity}>{r}</li>{/each}</ul>
                {/if}
                <dl>
                  <dt>Path</dt><dd class="mono">{e.path}</dd>
                  {#if e.args}<dt>Command line</dt><dd class="mono">{e.args}</dd>{/if}
                  {#if e.remote}<dt>{e.listen ? "Listening on" : "Connected to"}</dt><dd class="mono">{e.remote}</dd>{/if}
                  {#if e.signer}<dt>Signed by</dt><dd>{signerText(e.signer)}</dd>{/if}
                  <dt>Process</dt><dd class="mono">pid {e.pid}{e.ppid ? ` · parent ${e.ppid}` : ""} · {e.user}</dd>
                  {#if e.parent}<dt>Started by</dt><dd class="mono">{e.parent}</dd>{/if}
                </dl>
                {#if e.path.startsWith("/")}
                  <button class="lnk" on:click={() => dispatch("reveal", e.path)}>Show in Finder</button>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
      {#if source.length > SHOWN && rows.length === SHOWN}
        <p class="note">Showing the latest {SHOWN}. Filter to narrow it down.</p>
      {/if}
    {:else}
      <p class="note">
        {#if q}Nothing matches “{query}”.{:else if filter === "flagged"}Nothing flagged so far. Programs that are unsigned, run from odd folders or download and run code show up here.{:else}Nothing has started since the helper began watching.{/if}
      </p>
    {/if}
    <p class="note faint">
      The helper compares process lists {everySeconds(LIVE_EVERY_SECONDS)} and connections {everySeconds(LIVE_CONN_SECONDS)}, so something that runs
      for less than that can slip by. It changes nothing; it only reports.
    </p>
  {/if}
</div>

<style>
  .page { padding: 8px var(--gutter) 24px; display: flex; flex-direction: column; gap: 12px; width: 100%; max-width: 1180px; margin: 0 auto; }
  .head { display: flex; align-items: flex-end; gap: 20px; flex-wrap: wrap; padding: 0 0 4px; animation: rise 0.3s ease both; }
  .text { flex: 1 1 320px; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  h1 { margin: 0; font-size: 32px; line-height: 30px; }
  .sub { margin: 0; color: var(--ink-soft); max-width: 62ch; }
  .when { margin: 2px 0 0; font-size: 12px; color: var(--ink-faint); display: flex; align-items: center; gap: 6px; }
  .dot { width: 6px; height: 6px; border-radius: 50%; background: var(--keep); animation: live 2.4s ease-in-out infinite; }
  .dot.still { background: var(--ink-faint); animation: none; }
  @keyframes live { 0%, 100% { opacity: 1; } 50% { opacity: 0.35; } }
  .acts { flex: none; display: flex; gap: 8px; }
  .ghost {
    padding: 4px 11px; font-size: 12.5px; border-radius: 6px;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .ghost:hover { color: var(--ink); border-color: var(--ink-faint); }

  .empty {
    display: flex; flex-direction: column; align-items: flex-start; gap: 6px; padding: 16px 18px;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r);
  }
  .empty h2 { margin: 0; font-size: 21px; line-height: 1.15; }
  .empty p { margin: 0; font-size: 13px; color: var(--ink-soft); max-width: 60ch; }

  .bar { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
  .chip {
    box-sizing: border-box; height: 24px; padding: 0 10px; border-radius: 6px; font-size: 11.5px;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .chip span { font-family: var(--mono); font-size: 11px; margin-left: 4px; color: var(--ink-faint); }
  .chip:hover { border-color: var(--ink-faint); color: var(--ink); }
  .chip.on { background: var(--ink); border-color: var(--ink); color: var(--paper); }
  .chip.on span { color: var(--paper); opacity: 0.7; }
  .check { display: inline-flex; align-items: center; gap: 5px; margin: 0 6px; font-size: 12px; color: var(--ink-soft); }
  .check input { margin: 0; accent-color: var(--ink); }
  .search {
    flex: 1; min-width: 160px; box-sizing: border-box; height: 24px; padding: 0 9px; border-radius: 6px;
    font-size: 12px; font-family: var(--sans); line-height: 1;
    border: 1px solid var(--rule-strong); background: transparent; color: var(--ink-soft); outline: none;
  }
  .search::placeholder { color: var(--ink-faint); }
  .search:hover, .search:focus { border-color: var(--ink-faint); color: var(--ink); }

  .card {
    list-style: none; margin: 0; padding: 0;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r); box-shadow: var(--shadow); overflow: hidden;
  }
  li + li { border-top: 1px solid var(--rule); }
  li.exit .row { color: var(--ink-faint); }
  .row {
    display: flex; align-items: center; gap: 12px; width: 100%; min-width: 0; padding: 7px 14px;
    text-align: left; color: var(--ink-soft); font-size: 12.5px;
  }
  .row:hover { background: var(--card-sunken); }
  .t { flex: none; width: 58px; font-family: var(--mono); font-size: 11px; color: var(--ink-faint); }
  .v { flex: none; width: 66px; font-family: var(--mono); font-size: 10.5px; text-transform: uppercase; letter-spacing: 0.04em; color: var(--ink-faint); }
  .who { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 8px; overflow: hidden; white-space: nowrap; }
  .who b { font-weight: 600; color: var(--ink); overflow: hidden; text-overflow: ellipsis; flex: none; max-width: 50%; }
  li.exit .who b { color: var(--ink-soft); font-weight: 500; }
  .dir, .remote { font-family: var(--mono); font-size: 11px; color: var(--ink-faint); overflow: hidden; text-overflow: ellipsis; direction: rtl; text-align: left; }
  .remote { direction: ltr; color: var(--ink-soft); }
  .ended { flex: none; font-size: 11px; color: var(--ink-faint); }
  .user { flex: none; max-width: 120px; overflow: hidden; text-overflow: ellipsis; font-family: var(--mono); font-size: 11px; color: var(--ink-faint); }
  .tag {
    flex: none; width: 52px; text-align: center; font-family: var(--mono); font-size: 10px; text-transform: uppercase;
    letter-spacing: 0.03em; padding: 1px 0; border-radius: 4px;
  }
  .tag.high { color: var(--danger); background: var(--danger-bg); }
  .tag.medium { color: var(--copy); background: var(--copy-bg); }
  .tag.low { color: var(--ink-soft); background: var(--card-sunken); }

  .detail { padding: 4px 14px 12px 150px; display: flex; flex-direction: column; gap: 8px; align-items: flex-start; user-select: text; }
  .why { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 2px; font-size: 12.5px; }
  .why li { color: var(--ink); }
  .why li.high { color: var(--danger); }
  .why li.medium { color: var(--copy); }
  dl { margin: 0; display: grid; grid-template-columns: 110px 1fr; gap: 3px 12px; font-size: 12px; width: 100%; }
  dt { color: var(--ink-faint); }
  dd { margin: 0; color: var(--ink-soft); word-break: break-all; }
  .mono { font-family: var(--mono); font-size: 11px; }

  .lnk { color: var(--ink); font-size: 12.5px; text-decoration: underline; text-underline-offset: 2px; padding: 0; }
  .note { margin: 0; font-size: 12.5px; color: var(--ink-soft); }
  .faint { color: var(--ink-faint); }

  @media (max-width: 820px) {
    .detail { padding-left: 14px; }
    .user { display: none; }
  }
</style>
