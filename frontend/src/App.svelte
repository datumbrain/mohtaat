<script lang="ts">
  import { onMount } from "svelte";
  import {
    Sections,
    Current,
    StartScan,
    Ignore,
    Unignore,
    ExportReport,
    Reveal,
    FinishOnboarding,
    ShowAbout,
  } from "../wailsjs/go/main/App";
  import { EventsOn } from "../wailsjs/runtime/runtime";
  import CheckList from "./lib/CheckList.svelte";
  import CheckView from "./lib/CheckView.svelte";
  import Overview from "./lib/Overview.svelte";
  import Setup from "./lib/Setup.svelte";
  import TopBar from "./lib/TopBar.svelte";
  import type { CheckState, HelperStatus, SectionInfo } from "./lib/audit";

  // The overview of every check, or one check's own page (id is the check's
  // id there).
  type View = "overview" | "check";
  type Nav = { view: View; id: string | null };

  let view: View = "overview";
  let viewingId: string | null = null;

  // Expanded or collapsed (icons only) for the check list lives here: both
  // the top-bar toggle and ⌘B drive it, and it has to survive a relaunch.
  const SIDEBAR_KEY = "mohtaat:sidebarOpen";
  let sidebarExpanded = true;

  function toggleSidebar() {
    sidebarExpanded = !sidebarExpanded;
    try {
      localStorage.setItem(SIDEBAR_KEY, sidebarExpanded ? "1" : "0");
    } catch {
      // Nothing to persist to; the toggle still works for this session.
    }
  }

  function onKeydown(e: KeyboardEvent) {
    if (!(e.metaKey || e.ctrlKey) || e.altKey) return;
    const k = e.key.toLowerCase();
    if (k === "b") { e.preventDefault(); toggleSidebar(); }
    if (k === "[") { e.preventDefault(); goBack(); }
    if (k === "]") { e.preventDefault(); goForward(); }
  }

  // Where the window has been, so the top bar's arrows have something to walk.
  let stack: Nav[] = [{ view: "overview", id: null }];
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
  const openCheck = (id: string) => navigate({ view: "check", id });
  const goHome = () => navigate({ view: "overview", id: null });

  let sections: SectionInfo[] = [];
  // Every check's latest result, as checks.json has it; scan:check events
  // replace one entry at a time.
  let states: Record<string, CheckState> = {};
  let ignored = new Set<string>();
  let version = "";
  let helper: HelperStatus = "unavailable";
  let fda = false;
  // Whether the background monitor is feeding results in (helper approved
  // and connected). It keeps every check current, so there is no scan on
  // launch while it runs.
  let monitoring = false;
  // The setup guide's step while it is open, or null.
  let setupStep: number | null = null;

  // The scan running right now: one at a time, as the backend allows.
  // pending is what it has still to finish.
  type Scanning = { planned: string[]; pending: Set<string> };
  let scanning: Scanning | null = null;
  $: done = scanning ? scanning.planned.length - scanning.pending.size : 0;
  $: total = scanning?.planned.length ?? 0;

  $: checkInfo = view === "check" ? sections.find((s) => s.id === viewingId) ?? null : null;

  let toast = "";
  let toastTimer: ReturnType<typeof setTimeout>;
  function say(msg: string) {
    toast = msg;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (toast = ""), 3600);
  }

  // Runs the given checks (every check when none are given). password asks
  // macOS for an administrator password for this one scan when the admin
  // helper is not set up; otherwise admin checks wait for the helper.
  async function scan(checks: string[] = [], password = false) {
    if (scanning) return;
    try {
      await StartScan(checks, password);
      const planned = checks.length ? checks : sections.map((s) => s.id);
      scanning = { planned, pending: new Set(planned) };
    } catch (e) {
      say(String(e));
    }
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

  async function exportReport() {
    try {
      if (await ExportReport()) say("Report saved");
    } catch (e) {
      say(String(e));
    }
  }

  async function refresh() {
    const cur = await Current();
    states = (cur.checks ?? {}) as Record<string, CheckState>;
    helper = cur.helper as HelperStatus;
    fda = cur.fullDiskAccess;
    monitoring = cur.monitoring;
    return cur;
  }

  async function finishSetup(e: CustomEvent<{ scan: boolean }>) {
    setupStep = null;
    try {
      await FinishOnboarding();
    } catch {
      // Failing to remember it only means the guide shows again next launch.
    }
    if (e.detail.scan) scan();
  }

  function waitFor(cond: () => boolean, ms: number): Promise<void> {
    return new Promise((done) => {
      const start = Date.now();
      const tick = () => (cond() || Date.now() - start > ms ? done() : setTimeout(tick, 100));
      tick();
    });
  }

  type ScanEvent = { checks?: string[]; admin: boolean; message?: string; id?: string; state?: CheckState };

  onMount(() => {
    try {
      sidebarExpanded = localStorage.getItem(SIDEBAR_KEY) !== "0";
    } catch {
      // Storage-disabled hosts throw on access; defaulting to open is fine.
    }

    // Unsubscribed on teardown: a remount (hot reload) would otherwise leave
    // the old instance's listeners eating scan events meant for the new one.
    const offs: (() => void)[] = [];
    offs.push(EventsOn("scan:begin", (e: ScanEvent) => {
      const planned = e.checks ?? [];
      if (!scanning) scanning = { planned, pending: new Set(planned) };
    }));
    offs.push(EventsOn("scan:check", (e: ScanEvent) => {
      if (!e.id || !e.state) return;
      states = { ...states, [e.id]: e.state };
      if (scanning) {
        const pending = new Set(scanning.pending);
        pending.delete(e.id);
        scanning = { ...scanning, pending };
      }
    }));
    offs.push(EventsOn("scan:warning", (e: ScanEvent) => say(e.message ?? "")));
    offs.push(EventsOn("scan:done", () => {
      scanning = null;
      refresh().catch(() => {});
    }));
    offs.push(EventsOn("monitor:status", (on: boolean) => (monitoring = on)));
    // The monitor's state was copied in on connecting: what it found while
    // the app was closed.
    offs.push(EventsOn("state:changed", () => refresh().catch(() => {})));

    (async () => {
      sections = (await Sections()) ?? [];
      const cur = await refresh();
      ignored = new Set(cur.ignored ?? []);
      version = cur.version;
      if (cur.scanning) {
        // A reload in the middle of a scan: it is still running underneath.
        scanning = { planned: sections.map((s) => s.id), pending: new Set(sections.map((s) => s.id)) };
      } else if (!cur.onboarded) {
        setupStep = 0;
      } else {
        // Opening the app shows what is stored and refreshes it, unless the
        // background monitor is already doing that. The app connects to it
        // in the background, so give that a moment first.
        if (helper === "enabled") await waitFor(() => monitoring, 4000);
        if (!monitoring) scan();
      }
    })();

    return () => offs.forEach((off) => off());
  });
</script>

<svelte:window on:keydown={onKeydown} />

{#if setupStep !== null}
  <Setup
    step={setupStep}
    on:finish={finishSetup}
    on:perms={(e) => { helper = e.detail.helper; fda = e.detail.fullDiskAccess; }}
  />
{/if}

<div class="window">
<TopBar
  pinned={sidebarExpanded}
  {canBack}
  {canForward}
  progress={scanning ? { done, total } : null}
  on:toggle={toggleSidebar}
  on:back={goBack}
  on:forward={goForward}
/>
<div class="app-layout">
<CheckList
  expanded={sidebarExpanded}
  {sections}
  {states}
  {ignored}
  {helper}
  {fda}
  {version}
  pending={scanning?.pending ?? new Set()}
  homeActive={view === "overview"}
  activeId={view === "check" ? viewingId : null}
  on:home={goHome}
  on:open={(e) => openCheck(e.detail)}
  on:setup={(e) => (setupStep = e.detail)}
  on:about={() => ShowAbout()}
/>
<div class="shell">
  <main bind:this={main}>
    {#if view === "check" && checkInfo}
      <CheckView
        info={checkInfo}
        state={states[checkInfo.id] ?? null}
        {ignored}
        {helper}
        scanning={!!scanning}
        busy={!!scanning?.pending.has(checkInfo.id)}
        on:scan={(e) => checkInfo && scan([checkInfo.id], e.detail.password)}
        on:setup={(e) => (setupStep = e.detail)}
        on:reveal={reveal}
        on:review={review}
      />
    {:else}
      <Overview
        {sections}
        {states}
        {ignored}
        {helper}
        {monitoring}
        scanning={!!scanning}
        on:scan={() => scan()}
        on:password={(e) => scan(e.detail, true)}
        on:export={exportReport}
        on:open={(e) => openCheck(e.detail)}
        on:setup={(e) => (setupStep = e.detail)}
        on:reveal={reveal}
        on:review={review}
      />
    {/if}
  </main>
</div>
</div>
</div>

{#if toast}<div class="toast" role="status">{toast}</div>{/if}

<style>
  /* The top bar floats *over* the layout rather than sitting above it, so the
     check list's fill runs all the way to the top of the window and the
     traffic lights land on it instead of on a separate strip. Each pane below
     reserves the bar's height itself. */
  .window { position: relative; height: 100%; }
  .app-layout { display: flex; height: 100%; }
  .shell {
    display: flex; flex-direction: column; flex: 1; min-width: 0;
    height: 100%; padding-top: var(--topbar-h);
  }

  main { flex: 1; overflow-y: auto; }


  .toast {
    position: fixed; bottom: 52px; left: 50%; transform: translateX(-50%); z-index: 70;
    max-width: min(560px, 90vw);
    padding: 8px 14px; border-radius: 6px; font-size: 12.5px;
    background: var(--ink); color: var(--paper); box-shadow: var(--shadow);
    animation: rise 0.2s ease both;
  }
</style>
