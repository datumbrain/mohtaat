<script lang="ts">
  import { onMount } from "svelte";
  import { get } from "svelte/store";
  import {
    Sections,
    State,
    StartScan,
    Ignore,
    Unignore,
    ExportReport,
    Reveal,
    FinishOnboarding,
    HasFullDiskAccess,
    ShowAbout,
    ListAudits,
    GetAudit,
  } from "../wailsjs/go/main/App";
  import { EventsOn } from "../wailsjs/runtime/runtime";
  import CheckView from "./lib/CheckView.svelte";
  import Rail from "./lib/Rail.svelte";
  import Landing from "./lib/Landing.svelte";
  import Monogram from "./lib/Monogram.svelte";
  import Report from "./lib/Report.svelte";
  import Sidebar from "./lib/Sidebar.svelte";
  import TopBar from "./lib/TopBar.svelte";
  import Welcome from "./lib/Welcome.svelte";
  import { skippedChecks } from "./lib/auditOptions";
  import { visible, worst, flagged, type AuditRecord, type AuditResult, type Section, type SectionInfo } from "./lib/audit";

  // "new" is the audit setup screen, "scanning" the running audit's progress,
  // "audit" a finished audit's report, "check" one check's own page (id is the
  // check's id there).
  type View = "new" | "scanning" | "audit" | "check";
  type Nav = { view: View; id: string | null };

  let view: View = "new";
  let viewingId: string | null = null;

  // Pinned/unpinned for the history panel lives here, not in Sidebar: both the
  // top-bar toggle and ⌘B drive it, and it has to survive a relaunch. Pinned,
  // the panel is docked and takes its own column. Unpinned, it is hidden until
  // the pointer touches the window's left edge, then floats over the content
  // (a peek) and goes away again when the pointer leaves.
  const SIDEBAR_KEY = "mohtaat:sidebarOpen";
  let sidebarPinned = true;
  let peeking = false;
  let peekTimer: ReturnType<typeof setTimeout>;

  function peek(on: boolean) {
    clearTimeout(peekTimer);
    if (on) peeking = true;
    else peekTimer = setTimeout(() => (peeking = false), 200);
  }

  function toggleSidebar() {
    sidebarPinned = !sidebarPinned;
    clearTimeout(peekTimer);
    peeking = false;
    try {
      localStorage.setItem(SIDEBAR_KEY, sidebarPinned ? "1" : "0");
    } catch {
      // Nothing to persist to; the toggle still works for this session.
    }
  }

  function onKeydown(e: KeyboardEvent) {
    if (!(e.metaKey || e.ctrlKey) || e.altKey) return;
    const k = e.key.toLowerCase();
    if (k === "b") { e.preventDefault(); toggleSidebar(); }
    if (k === "n") { e.preventDefault(); goHome(); }
    if (k === "[") { e.preventDefault(); goBack(); }
    if (k === "]") { e.preventDefault(); goForward(); }
  }

  // Where the window has been, so the top bar's arrows have something to walk.
  let stack: Nav[] = [{ view: "new", id: null }];
  let cursor = 0;
  $: canBack = cursor > 0;
  $: canForward = cursor < stack.length - 1;

  let main: HTMLElement;

  function applyNav(n: Nav) {
    view = n.view;
    viewingId = n.id;
    main?.scrollTo(0, 0);
  }
  function navigate(n: Nav) {
    if (n.view === view && n.id === viewingId) return;
    stack = [...stack.slice(0, cursor + 1), n];
    cursor = stack.length - 1;
    applyNav(n);
  }
  // A screen that turns into another on its own — a watched audit finishing —
  // takes the current entry's place rather than pushing a new one, so "back"
  // never leads to the progress screen of an audit that is already done.
  function replaceNav(n: Nav) {
    stack = [...stack.slice(0, cursor), n, ...stack.slice(cursor + 1)];
    applyNav(n);
  }
  function goBack() {
    if (!canBack) return;
    cursor -= 1;
    applyNav(stack[cursor]);
  }
  function goForward() {
    if (!canForward) return;
    cursor += 1;
    applyNav(stack[cursor]);
  }
  function openCheck(id: string) {
    navigate({ view: "check", id });
  }
  function goHome() {
    navigate({ view: "new", id: null });
  }

  let sections: SectionInfo[] = [];
  let history: AuditRecord[] = [];
  let historyError = "";
  // Every report opened this session, so going back to one is instant.
  let resultsById: Record<string, AuditResult> = {};
  let ignored = new Set<string>();
  let version = "";
  let fda = false;
  let showWelcome = false;

  // The audit running right now: one at a time, as the backend allows.
  type Active = { id: string; from: string | null; admin: boolean; planned: string[]; results: Record<string, Section>; warning: string; usedAdmin: boolean };
  let active: Active | null = null;
  $: done = active ? Object.keys(active.results).length : 0;
  $: total = active?.planned.length ?? 0;
  $: pct = total ? Math.round((done / total) * 100) : 0;
  $: lastFinished = active ? Object.values(active.results).at(-1) : undefined;

  $: result = (viewingId && resultsById[viewingId]) || null;
  $: record = history.find((r) => r.id === viewingId) ?? null;
  const tally = (r: AuditResult, sev: string, ig: Set<string>) =>
    r.sections.reduce((n, s) => n + visible(s, ig).filter((f) => f.severity === sev).length, 0);
  $: tallies = view === "audit" && result
    ? { checks: result.sections.length, high: tally(result, "high", ignored), medium: tally(result, "medium", ignored), low: tally(result, "low", ignored) }
    : null;
  $: latest = history[0] ?? null;

  // The newest saved run of each check, found by walking history newest first;
  // it drives the rail's dots and a check's own page. A check that was skipped
  // (needed admin) doesn't count as having run.
  $: latestBySection = (() => {
    const m: Record<string, { section: Section; result: AuditResult }> = {};
    for (const r of history) {
      const res = resultsById[r.id];
      if (!res) continue;
      for (const s of res.sections) if (!m[s.id] && !s.skipped) m[s.id] = { section: s, result: res };
    }
    return m;
  })();
  // Only checks with something to review get a mark on the rail: a clean or
  // never-run check stays quiet, so a mark always means "look here".
  $: railStatus = Object.fromEntries(
    Object.entries(latestBySection).flatMap(([id, { section }]) => {
      const n = flagged(section, ignored).length;
      return n ? [[id, { sev: worst(section, ignored), n }]] : [];
    }),
  ) as Record<string, { sev: "high" | "medium" | "low"; n: number }>;
  $: checkInfo = view === "check" ? sections.find((s) => s.id === viewingId) ?? null : null;
  $: checkResult = (() => {
    const hit = view === "check" && viewingId ? latestBySection[viewingId] : null;
    return hit ? { ...hit.result, id: `${hit.result.id}:${viewingId}`, sections: [hit.section] } : null;
  })();

  // Reads the newest few saved audits so the rail can show where each check
  // last stood without opening them one by one.
  async function warm() {
    const need = history.slice(0, 12).filter((r) => !resultsById[r.id]);
    const got = await Promise.all(need.map((r) => GetAudit(r.id).catch(() => null)));
    const add: Record<string, AuditResult> = {};
    got.forEach((g, i) => { if (g) add[need[i].id] = g as AuditResult; });
    if (Object.keys(add).length) resultsById = { ...resultsById, ...add };
  }

  let toast = "";
  let toastTimer: ReturnType<typeof setTimeout>;
  function say(msg: string) {
    toast = msg;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (toast = ""), 2600);
  }

  async function refreshHistory() {
    historyError = "";
    try {
      history = ((await ListAudits()) ?? []) as AuditRecord[];
    } catch (e) {
      historyError = String(e);
    }
  }

  async function startScan(admin: boolean, checks: string[], from: string | null = null) {
    if (active) {
      navigate({ view: "scanning", id: active.id });
      return;
    }
    try {
      const id = await StartScan(admin, checks);
      const planned = checks.length ? checks : sections.map((s) => s.id);
      active = { id, from, admin, planned, results: {}, warning: "", usedAdmin: false };
      navigate({ view: "scanning", id });
    } catch (e) {
      say(String(e));
    }
  }

  // Audit again: the same mode and the same checks as the report on screen.
  function rerun(r: AuditResult) {
    startScan(r.admin, r.sections.map((s) => s.id));
  }

  async function openAudit(id: string) {
    if (active?.id === id) {
      navigate({ view: "scanning", id });
      return;
    }
    if (!resultsById[id]) {
      try {
        const saved = await GetAudit(id);
        if (!saved) {
          say("This audit's report is no longer kept.");
          return;
        }
        resultsById = { ...resultsById, [id]: saved as AuditResult };
      } catch (e) {
        say(String(e));
        return;
      }
    }
    navigate({ view: "audit", id });
  }

  async function review(e: CustomEvent<{ id: string; on: boolean }>) {
    const { id, on } = e.detail;
    try {
      if (on) await Ignore(id); else await Unignore(id);
      const next = new Set(ignored);
      on ? next.add(id) : next.delete(id);
      ignored = next;
    } catch (err) {
      say(String(err));
    }
  }

  function reveal(e: CustomEvent<string>) {
    Reveal(e.detail).catch((err) => say(String(err)));
  }

  async function exportReport(id: string) {
    try {
      if (await ExportReport(id)) say("Report saved");
    } catch (e) {
      say(String(e));
    }
  }

  async function recheckFda() {
    try {
      fda = await HasFullDiskAccess();
    } catch {
      fda = false;
    }
  }

  async function finishWelcome(e: CustomEvent<{ scan: boolean }>) {
    showWelcome = false;
    try {
      await FinishOnboarding();
    } catch {
      // Failing to remember it only means it shows again next launch.
    }
    recheckFda();
    if (e.detail.scan) {
      const skip = get(skippedChecks);
      startScan(false, sections.map((s) => s.id).filter((id) => !skip.includes(id)));
    }
  }

  function when(iso: string): string {
    const d = new Date(iso);
    return isNaN(d.getTime()) ? "" : d.toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
  }

  type ScanEvent = { id: string; section?: Section; admin: boolean; message?: string; record?: AuditRecord };

  onMount(() => {
    try {
      sidebarPinned = localStorage.getItem(SIDEBAR_KEY) !== "0";
    } catch {
      // Storage-disabled hosts throw on access; defaulting to open is fine.
    }

    // Unsubscribed on teardown: a remount (hot reload) would otherwise leave
    // the old instance's listeners eating scan events meant for the new one.
    const offs: (() => void)[] = [];
    offs.push(EventsOn("scan:warning", (e: ScanEvent) => {
      if (active?.id === e.id) active = { ...active, warning: e.message ?? "" };
    }));
    offs.push(EventsOn("scan:begin", (e: ScanEvent) => {
      if (active?.id === e.id) active = { ...active, usedAdmin: e.admin };
    }));
    offs.push(EventsOn("scan:section", (e: ScanEvent) => {
      if (active?.id === e.id && e.section) active = { ...active, results: { ...active.results, [e.section.id]: e.section } };
    }));
    offs.push(EventsOn("scan:done", async (e: ScanEvent) => {
      const from = active?.id === e.id ? active.from : null;
      // The audit is over whatever happens while loading its report, so the
      // running state always clears; otherwise one failed read leaves the
      // window showing a finished audit as still running.
      try {
        await refreshHistory();
        const saved = await GetAudit(e.id);
        if (saved) resultsById = { ...resultsById, [e.id]: saved as AuditResult };
      } catch (err) {
        say(String(err));
      } finally {
        active = null;
      }
      warm().catch(() => {});
      // A scan started from a check's page returns to that page.
      if (viewingId === e.id) replaceNav(from ? { view: "check", id: from } : { view: "audit", id: e.id });
    }));
    offs.push(EventsOn("scan:failed", (e: ScanEvent) => {
      active = null;
      say(e.message ?? "The audit failed.");
      if (viewingId === e.id) replaceNav({ view: "new", id: null });
    }));

    (async () => {
      sections = (await Sections()) ?? [];
      await refreshHistory();
      warm();
      const st = await State();
      ignored = new Set(st.ignored ?? []);
      version = st.version;
      showWelcome = !st.onboarded;
      recheckFda();
    })();

    return () => offs.forEach((off) => off());
  });
</script>

<svelte:window on:keydown={onKeydown} />

{#if showWelcome}<Welcome on:finish={finishWelcome} />{/if}

<div class="window">
<TopBar
  pinned={sidebarPinned}
  {canBack}
  {canForward}
  {tallies}
  on:toggle={toggleSidebar}
  on:back={goBack}
  on:forward={goForward}
/>
<div class="app-layout">
<Rail
  {sections}
  status={railStatus}
  homeActive={view === "new"}
  activeId={view === "check" ? viewingId : null}
  on:home={goHome}
  on:open={(e) => openCheck(e.detail)}
/>
<div class="side-slot" class:pinned={sidebarPinned}>
{#if !sidebarPinned && !peeking}
  <div class="edge" on:mouseenter={() => peek(true)} role="presentation"></div>
{/if}
<Sidebar
  open={sidebarPinned || peeking}
  floating={!sidebarPinned}
  on:pointerenter={() => !sidebarPinned && peek(true)}
  on:pointerleave={() => !sidebarPinned && peek(false)}
  {version}
  {history}
  error={historyError}
  active={active ? { id: active.id, admin: active.admin, done, total } : null}
  selectedId={view === "audit" || view === "scanning" ? viewingId : null}
  on:select={(e) => openAudit(e.detail)}
  on:home={goHome}
  on:guide={() => (showWelcome = true)}
  on:about={() => ShowAbout()}
/>
</div>
<div class="shell">
  <main bind:this={main}>
    {#if view === "new"}
      {#if active}
        {@const run = active}
        <div class="live-banner">
          <span class="run-label">AUDIT</span>
          <code class="fp">#{run.id.slice(-8)}</code>
          <span class="live-text">Running… {done}/{total} checks done ({pct}%)</span>
          <span class="grow"></span>
          <button class="ghost" on:click={() => navigate({ view: "scanning", id: run.id })}>View</button>
        </div>
      {/if}
      <Landing
        {sections}
        {fda}
        scanning={!!active}
        last={latest ? { at: Date.parse(latest.startedAt) / 1000, high: latest.high, medium: latest.medium, low: latest.low } : null}
        on:scan={(e) => startScan(e.detail.admin, e.detail.checks)}
        on:recheck={recheckFda}
        on:overview={() => latest && openAudit(latest.id)}
        on:export={() => latest && exportReport(latest.id)}
      />
    {:else if view === "scanning" && active}
      <div class="empty">
        <Monogram class="mark" animate />
        <div class="run-pill" title={active.id}>
          <span class="run-label">AUDIT</span>
          <code class="fp">#{active.id.slice(-8)}</code>
        </div>
        <p class="lede">Checking {Math.min(done + 1, total)} of {total}</p>
        <div class="bar" role="progressbar" aria-valuenow={done} aria-valuemin={0} aria-valuemax={total}>
          <span style="width:{pct}%"></span>
        </div>
        <p class="sub mono">{lastFinished ? `${lastFinished.title} done` : "starting…"}</p>
        <p class="sub">{active.usedAdmin ? "Running with admin rights." : "Running as you."} Nothing is changed and nothing leaves this Mac.</p>
        {#if active.warning}<p class="note">{active.warning}</p>{/if}
        <div class="scan-actions">
          <button class="ghost" on:click={goHome}>Continue in background</button>
        </div>
      </div>
    {:else if view === "check" && checkInfo}
      <CheckView
        info={checkInfo}
        result={checkResult}
        {ignored}
        scanning={!!active}
        on:scan={(e) => startScan(e.detail.admin, [checkInfo.id], checkInfo.id)}
        on:reveal={reveal}
        on:review={review}
      />
    {:else if view === "audit" && result}
      <Report
        {result}
        {ignored}
        on:reveal={reveal}
        on:review={review}
        on:export={() => result && exportReport(result.id)}
        on:rerun={() => result && rerun(result)}
      />
    {/if}
  </main>

  {#if view === "audit" && result && tallies}
    <footer>
      <div class="tally">
        <b>{tallies.high + tallies.medium + tallies.low}</b> flagged<span class="sep">&nbsp;/&nbsp;</span><b>{tallies.checks}</b> checks
      </div>
      <span class="foot-note" title="A saved audit — this Mac may have changed since.">Audited {when(result.startedAt)}</span>
      <span class="foot-detail">
        {result.admin ? "With admin checks." : "As you, without admin checks."}{#if record?.skipped}{" "}{record.skipped} skipped.{/if}{#if ignored.size}{" "}{ignored.size} marked as reviewed.{/if}
      </span>
      {#if latest && latest.id !== result.id}
        <button class="ghost compact" on:click={() => latest && openAudit(latest.id)}>Latest audit</button>
      {/if}
    </footer>
  {/if}
</div>
</div>
</div>

{#if toast}<div class="toast" role="status">{toast}</div>{/if}

<style>
  /* The top bar floats *over* the layout rather than sitting above it, so the
     sidebar's fill runs all the way to the top of the window and the traffic
     lights land on it instead of on a separate strip. Each pane below
     reserves the bar's height itself. */
  .window { position: relative; height: 100%; }
  .app-layout { display: flex; height: 100%; }
  /* The docked column. Unpinned it has no width, so the content fills the
     window and the sidebar floats over it from inside this zero-width slot. */
  .side-slot { position: relative; flex: none; height: 100%; width: 0; z-index: 4; }
  .side-slot.pinned { width: auto; }
  /* A strip down the left edge that wakes the peek; below the top bar so the
     window controls stay clickable. */
  .edge {
    position: absolute; left: 0; top: var(--topbar-h); bottom: 0; width: 8px; z-index: 1;
  }
  .shell {
    display: flex; flex-direction: column; flex: 1; min-width: 0;
    height: 100%; padding-top: var(--topbar-h);
  }

  main { flex: 1; overflow-y: auto; }
  .grow { flex: 1; }
  .sep { color: var(--ink-faint); }

  .empty {
    height: 100%; display: flex; flex-direction: column;
    align-items: center; justify-content: center; gap: 10px;
    padding: 32px; text-align: center;
  }
  .empty > :global(.mark) { height: 56px; width: auto; margin-bottom: 4px; }
  .lede { font-family: var(--serif); font-size: 28px; line-height: 1.15; letter-spacing: -0.005em; margin: 0; }
  .sub { margin: 0; color: var(--ink-soft); max-width: 44ch; }
  .sub.mono { font-family: var(--mono); font-size: 12px; color: var(--ink-faint); }

  .run-pill { display: flex; align-items: center; gap: 6px; }
  .run-label { font-family: var(--mono); font-size: 10px; font-weight: 700; letter-spacing: 0.03em; color: var(--ink-faint); }
  .fp {
    font-family: var(--mono); font-size: 11.5px; color: var(--ink-soft); background: var(--card);
    padding: 2px 6px; border-radius: 4px;
  }

  .bar { width: min(360px, 70vw); height: 4px; border-radius: 99px; background: var(--rule); overflow: hidden; }
  .bar span { position: relative; display: block; height: 100%; background: var(--ink); transition: width 0.25s ease; overflow: hidden; }
  .bar span::after {
    content: ""; position: absolute; inset: 0;
    background: linear-gradient(90deg, transparent, color-mix(in srgb, var(--paper) 55%, transparent), transparent);
    animation: sheen 1.4s ease-in-out infinite;
  }
  @keyframes sheen { from { transform: translateX(-100%); } to { transform: translateX(100%); } }

  .note {
    margin: 0; padding: 9px 12px; border-radius: var(--r); font-size: 12.5px; line-height: 1.5;
    background: var(--card-sunken); color: var(--ink-soft); max-width: 60ch;
  }
  .scan-actions { display: flex; gap: 8px; margin-top: 6px; }

  .ghost {
    padding: 3px 9px; font-size: 13px; border-radius: 5px;
    border: 1px solid var(--rule-strong); color: var(--ink-soft); white-space: nowrap;
  }
  .ghost:hover { color: var(--ink); border-color: var(--ink-faint); }
  .ghost.compact { flex: none; padding: 1px 7px; font-size: 11.5px; }

  .live-banner {
    display: flex; align-items: center; gap: 10px;
    padding: 8px 14px; background: var(--link-bg);
    border-bottom: 1px solid var(--rule); font-size: 13px;
  }
  .live-text { font-family: var(--mono); font-size: 12px; color: var(--ink-soft); }

  footer {
    display: flex; align-items: center; gap: 12px;
    box-sizing: border-box; flex: none; height: 40px; padding: 0 14px; background: var(--card); border-top: 1px solid var(--rule);
    white-space: nowrap;
  }
  .tally { flex: none; font-family: var(--mono); font-size: 11.5px; color: var(--ink-soft); }
  .tally b { color: var(--ink); }
  .foot-note { flex: none; font-size: 11.5px; color: var(--ink-faint); }
  .foot-detail { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; font-size: 11.5px; color: var(--ink-faint); }

  .toast {
    position: fixed; bottom: 44px; left: 50%; transform: translateX(-50%); z-index: 70;
    padding: 8px 14px; border-radius: 6px; font-size: 12.5px;
    background: var(--ink); color: var(--paper); box-shadow: var(--shadow);
    animation: rise 0.2s ease both;
  }
</style>
