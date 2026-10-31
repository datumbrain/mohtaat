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
    LiveEvents,
    TakePendingOpen,
    UpdateCheck,
    CheckForUpdate,
  } from "../wailsjs/go/main/App";
  import { EventsOn } from "../wailsjs/runtime/runtime";
  import CheckList from "./lib/CheckList.svelte";
  import CheckView from "./lib/CheckView.svelte";
  import LiveView from "./lib/LiveView.svelte";
  import Overview from "./lib/Overview.svelte";
  import Setup from "./lib/Setup.svelte";
  import TopBar from "./lib/TopBar.svelte";
  import Updates, { type UpdateInfo } from "./lib/Updates.svelte";
  import { liveFlagged, type CheckState, type HelperProblem, type HelperStatus, type LiveEvent, type NotesStatus, type SectionInfo } from "./lib/audit";
  import { fdaDone } from "./lib/setup";

  // The overview of every check, live activity, or one check's own page (id
  // is the check's id there).
  type View = "overview" | "live" | "check";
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
  const goLive = () => navigate({ view: "live", id: null });

  // A clicked notification names the check it is about, or "live".
  function openFrom(id: string) {
    if (!id) return;
    if (id === "live") goLive();
    else if (sections.some((s) => s.id === id)) openCheck(id);
  }

  let sections: SectionInfo[] = [];
  // Every check's latest result, as checks.json has it; scan:check events
  // replace one entry at a time.
  let states: Record<string, CheckState> = {};
  let ignored = new Set<string>();
  let version = "";
  let helper: HelperStatus = "unavailable";
  // Approved but not answering, and why (perms.go).
  let helperRunning = false;
  let helperProblem: HelperProblem = "";
  let fda = false;
  let notes: NotesStatus = "unavailable";

  // What the process watcher reported, oldest first, as the app holds it.
  const LIVE_KEEP = 1000;
  let live: LiveEvent[] = [];
  // The newest live event seen on the Live page; flagged ones after it get
  // a count in the sidebar.
  let liveSeen = 0;
  $: if (view === "live" && live.length) liveSeen = live[live.length - 1].seq;
  $: liveUnseen = live.filter((e) => e.seq > liveSeen && liveFlagged(e)).length;

  async function loadLive() {
    try {
      live = ((await LiveEvents()) ?? []) as LiveEvent[];
    } catch {
      // Nothing to show until the next event.
    }
  }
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

  // The update dialog while it is open (Updates.svelte), and a newer version
  // found and put off, which the sidebar keeps pointing at.
  let updates: { start: "ask" | "check" | "found"; found: UpdateInfo | null } | null = null;
  let updateWaiting: UpdateInfo | null = null;

  // On start: ask whether to check, unless the user chose to always check,
  // in which case check quietly and speak up only when there is an update.
  async function startupUpdates() {
    try {
      if ((await UpdateCheck()) !== "always") {
        updates = { start: "ask", found: null };
        return;
      }
      const info = (await CheckForUpdate()) as UpdateInfo;
      if (info.available) {
        updateWaiting = info;
        updates = { start: "found", found: info };
      }
    } catch {
      // Offline or the server is down: nothing to say on start.
    }
  }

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
    helperRunning = cur.helperRunning;
    helperProblem = cur.helperProblem as HelperProblem;
    fda = fdaDone(cur);
    notes = cur.notifications as NotesStatus;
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
    startupUpdates();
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
    offs.push(EventsOn("live:event", (e: LiveEvent) => {
      live = live.length >= LIVE_KEEP ? [...live.slice(live.length - LIVE_KEEP + 1), e] : [...live, e];
    }));
    // The daemon's backlog replaced the app's, numbered afresh after a
    // daemon restart.
    offs.push(EventsOn("live:reset", () => {
      liveSeen = 0;
      loadLive();
    }));
    offs.push(EventsOn("open:check", () => {
      TakePendingOpen().then(openFrom).catch(() => {});
    }));

    (async () => {
      sections = (await Sections()) ?? [];
      loadLive();
      const cur = await refresh();
      // Launched by clicking a notification.
      openFrom(await TakePendingOpen().catch(() => ""));
      ignored = new Set(cur.ignored ?? []);
      version = cur.version;
      // On a first run this waits for the setup guide (finishSetup).
      if (cur.onboarded) startupUpdates();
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

{#if updates && setupStep === null}
  <Updates
    start={updates.start}
    found={updates.found}
    on:close={(e) => {
      updates = null;
      updateWaiting = e.detail;
    }}
  />
{/if}

{#if setupStep !== null}
  <Setup
    step={setupStep}
    on:finish={finishSetup}
    on:perms={(e) => {
      helper = e.detail.helper;
      helperRunning = e.detail.helperRunning;
      helperProblem = e.detail.helperProblem;
      fda = fdaDone(e.detail);
      notes = e.detail.notifications;
    }}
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
  {helperRunning}
  {fda}
  {notes}
  {liveUnseen}
  liveActive={view === "live"}
  {version}
  pending={scanning?.pending ?? new Set()}
  homeActive={view === "overview"}
  activeId={view === "check" ? viewingId : null}
  on:home={goHome}
  on:live={goLive}
  on:open={(e) => openCheck(e.detail)}
  on:setup={(e) => (setupStep = e.detail)}
  on:about={() => ShowAbout()}
  updateWaiting={!!updateWaiting}
  on:updates={() => (updates = updateWaiting ? { start: "found", found: updateWaiting } : { start: "check", found: null })}
/>
<div class="shell">
  <main bind:this={main}>
    {#if view === "live"}
      <LiveView
        events={live}
        {monitoring}
        {helper}
        {helperProblem}
        on:setup={(e) => (setupStep = e.detail)}
        on:reveal={reveal}
      />
    {:else if view === "check" && checkInfo}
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
