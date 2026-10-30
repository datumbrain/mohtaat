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
  import { visible, type CheckState, type HelperStatus, type SectionInfo } from "./lib/audit";

  // The overview of every check, or one check's own page (id is the check's
  // id there).
  type View = "overview" | "check";
  type Nav = { view: View; id: string | null };

  let view: View = "overview";
  let viewingId: string | null = null;

  // Pinned/unpinned for the check list lives here: both the top-bar toggle
  // and ⌘B drive it, and it has to survive a relaunch. Pinned, the list is
  // docked and takes its own column. Unpinned, it is hidden until the pointer
  // touches the window's left edge, then floats over the content (a peek)
  // and goes away again when the pointer leaves.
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
  // The setup guide's step while it is open, or null.
  let setupStep: number | null = null;

  // The scan running right now: one at a time, as the backend allows.
  // pending is what it has still to finish.
  type Scanning = { planned: string[]; pending: Set<string> };
  let scanning: Scanning | null = null;
  $: done = scanning ? scanning.planned.length - scanning.pending.size : 0;
  $: total = scanning?.planned.length ?? 0;

  const tally = (sev: string, ig: Set<string>) =>
    Object.values(states).reduce((n, st) => n + visible(st.section, ig).filter((f) => f.severity === sev).length, 0);
  $: tallies = Object.keys(states).length
    ? { checks: Object.keys(states).length, high: tally("high", ignored), medium: tally("medium", ignored), low: tally("low", ignored) }
    : null;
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

  type ScanEvent = { checks?: string[]; admin: boolean; message?: string; id?: string; state?: CheckState };

  onMount(() => {
    try {
      sidebarPinned = localStorage.getItem(SIDEBAR_KEY) !== "0";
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
        // Opening the app shows what is stored and refreshes it.
        scan();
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
  pinned={sidebarPinned}
  {canBack}
  {canForward}
  {tallies}
  on:toggle={toggleSidebar}
  on:back={goBack}
  on:forward={goForward}
/>
{#if scanning}
  <!-- Progress is a thin line under the top bar, not a screen of its own. -->
  <div
    class="progress"
    class:waiting={done === 0}
    role="progressbar"
    aria-label="Scanning"
    aria-valuenow={done}
    aria-valuemin={0}
    aria-valuemax={total}
    title="Scanning {done}/{total}"
  >
    <span style="width:{total ? Math.max(4, Math.round((done / total) * 100)) : 4}%"></span>
  </div>
{/if}
<div class="app-layout">
<div class="side-slot" class:pinned={sidebarPinned}>
{#if !sidebarPinned && !peeking}
  <div class="edge" on:mouseenter={() => peek(true)} role="presentation"></div>
{/if}
<CheckList
  open={sidebarPinned || peeking}
  floating={!sidebarPinned}
  on:pointerenter={() => !sidebarPinned && peek(true)}
  on:pointerleave={() => !sidebarPinned && peek(false)}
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
</div>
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
  /* The docked column. Unpinned it has no width, so the content fills the
     window and the list floats over it from inside this zero-width slot. */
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

  .progress {
    position: absolute; top: var(--topbar-h); left: 0; right: 0; z-index: 6; height: 2px;
    pointer-events: none;
  }
  .progress span { display: block; height: 100%; background: var(--ink); transition: width 0.3s ease; }
  /* Before the first check lands (the admin batch can take a few seconds),
     a short segment breathes so the line never looks stuck. */
  .progress.waiting span { animation: breathe 1.2s ease-in-out infinite; }
  @keyframes breathe { 0%, 100% { opacity: 1; } 50% { opacity: 0.3; } }

  .toast {
    position: fixed; bottom: 52px; left: 50%; transform: translateX(-50%); z-index: 70;
    max-width: min(560px, 90vw);
    padding: 8px 14px; border-radius: 6px; font-size: 12.5px;
    background: var(--ink); color: var(--paper); box-shadow: var(--shadow);
    animation: rise 0.2s ease both;
  }
</style>
