<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { HOME_ICON, LIVE_ICON, iconFor, shortTitle } from "./checkIcons";
  import { isStale, statusOf, type CheckState, type HelperStatus, type NotesStatus, type SectionInfo } from "./audit";

  // Expanded shows icons and names; collapsed narrows to an icon rail with a
  // count on each check. It never hides completely. App owns the state,
  // since both the top-bar toggle and ⌘B drive it.
  export let expanded = true;
  export let sections: SectionInfo[] = [];
  export let states: Record<string, CheckState> = {};
  export let ignored: Set<string>;
  // The check whose page is open, or null on the overview.
  export let activeId: string | null = null;
  export let homeActive = false;
  export let liveActive = false;
  // Flagged live activity not looked at yet.
  export let liveUnseen = 0;
  // Checks still waiting in the scan that is running, if any.
  export let pending: Set<string> = new Set();
  export let helper: HelperStatus = "unavailable";
  // Whether an approved helper answers.
  export let helperRunning = false;
  export let fda = false;
  export let notes: NotesStatus = "unavailable";
  // Release tag shown in the footer; empty until the backend answers.
  export let version = "";
  // A newer version the update check found and the user put off.
  export let updateWaiting = false;

  // setup opens the setup guide at a step: 1 is the admin helper, 2 Full
  // Disk Access, 3 notifications.
  const dispatch = createEventDispatcher<{ home: void; live: void; open: string; setup: number; about: void; updates: void }>();
  $: notesOn = notes === "authorized" || notes === "provisional";

  // Staleness is judged against the time the states last changed.
  let now = Date.now();
  $: if (states) now = Date.now();
  $: totalReview = sections.reduce((n, s) => {
    const st = statusOf(states[s.id], ignored);
    return n + (st.kind === "review" ? st.n : 0);
  }, 0);

  const helperLabel: Record<HelperStatus, string> = {
    enabled: "on",
    requiresApproval: "approve",
    notRegistered: "off",
    unavailable: "off",
  };
  $: helperOn = helper === "enabled" && helperRunning;
  $: helperText = helper === "enabled" && !helperRunning ? "stopped" : helperLabel[helper];

  // Lucide "key-round" and "hard-drive": the two permissions as icons for the
  // collapsed rail.
  const KEY_ICON = ["M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z", "M16.5 7.5h.01"];
  const DISK_ICON = ["M22 12H2", "M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z", "M6 16h.01", "M10 16h.01"];
  // Lucide "bell".
  const BELL_ICON = ["M10.268 21a2 2 0 0 0 3.464 0", "M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326"];
  // Lucide "circle-arrow-down".
  const UPDATE_ICON = ["M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20", "M12 8v8", "m8 12 4 4 4-4"];
  const HELP_ICON = ["M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20", "M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3", "M12 17h.01"];

  const statusText = (title: string, st: CheckState | undefined, waiting: boolean) => {
    if (waiting) return `${title}: scanning`;
    const s = statusOf(st, ignored);
    if (s.kind === "review") return `${title}: ${s.n} to review`;
    if (s.kind === "needsAdmin") return `${title}: needs admin`;
    if (s.kind === "notScanned") return `${title}: not scanned`;
    return `${title}: ${isStale(st, now) ? "stale" : "clean"}`;
  };
</script>

<aside class="list" class:collapsed={!expanded}>
  <nav class="content" aria-label="Checks">
    <button class="row home" class:on={homeActive} on:click={() => dispatch("home")} title={expanded ? "" : totalReview ? `Overview: ${totalReview} to review` : "Overview"}>
      <span class="icon">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each HOME_ICON as d}<path {d} />{/each}</svg>
        {#if totalReview}<span class="badge review">{totalReview > 99 ? "99+" : totalReview}</span>{/if}
      </span>
      <span class="name">Overview</span>
      {#if totalReview}<span class="state review">{totalReview}</span>{/if}
    </button>
    <button class="row home" class:on={liveActive} on:click={() => dispatch("live")} title={expanded ? "" : liveUnseen ? `Live: ${liveUnseen} new flagged` : "Live activity"}>
      <span class="icon">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each LIVE_ICON as d}<path {d} />{/each}</svg>
        {#if liveUnseen}<span class="badge high">{liveUnseen > 99 ? "99+" : liveUnseen}</span>{/if}
      </span>
      <span class="name">Live</span>
      {#if liveUnseen}<span class="state high">{liveUnseen}</span>{/if}
    </button>

    <h2 class="label">Checks</h2>
    {#each sections as s (s.id)}
      {@const st = states[s.id]}
      {@const status = statusOf(st, ignored)}
      <button class="row" class:on={activeId === s.id} on:click={() => dispatch("open", s.id)} title={`${statusText(s.title, st, pending.has(s.id))}. ${s.description}`} aria-label={s.title}>
        <span class="icon">
          <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each iconFor(s.id) as d}<path {d} />{/each}</svg>
          {#if pending.has(s.id)}
            <span class="mark scanning" aria-hidden="true"></span>
          {:else if status.kind === "review"}
            <span class="badge {status.sev}" aria-hidden="true">{status.n > 99 ? "99+" : status.n}</span>
          {:else if status.kind === "needsAdmin"}
            <span class="mark admin" aria-hidden="true"></span>
          {/if}
        </span>
        <span class="name">{shortTitle(s.id, s.title)}</span>
        <!-- Short on purpose, so every check's name fits in full. The row's
             tooltip spells the state out. -->
        {#if pending.has(s.id)}
          <span class="state"><span class="pulse" aria-label="Scanning"></span></span>
        {:else if status.kind === "review"}
          <span class="state {status.sev}" class:dim={isStale(st, now)}>{status.n}</span>
        {:else if status.kind === "needsAdmin"}
          <span class="state faint">admin</span>
        {:else if status.kind === "notScanned"}
          <span class="state faint">–</span>
        {:else if isStale(st, now)}
          <span class="state stale">stale</span>
        {:else}
          <span class="state clean" aria-label="Clean">
            <svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7" /></svg>
          </span>
        {/if}
      </button>
    {/each}
  </nav>

  <div class="perms">
    <h2 class="label">Permissions</h2>
    <button class="row perm" on:click={() => dispatch("setup", 1)} title={expanded ? "" : `Admin helper: ${helperText}`}>
      <span class="icon">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each KEY_ICON as d}<path {d} />{/each}</svg>
        <span class="mark" class:ok={helperOn} aria-hidden="true"></span>
      </span>
      <span class="name">Admin helper</span>
      <span class="pill" class:on={helperOn} class:warn={helper === "enabled" && !helperRunning}>{helperText}</span>
    </button>
    <button class="row perm" on:click={() => dispatch("setup", 2)} title={expanded ? "" : `Full Disk Access: ${fda ? "on" : "off"}`}>
      <span class="icon">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each DISK_ICON as d}<path {d} />{/each}</svg>
        <span class="mark" class:ok={fda} aria-hidden="true"></span>
      </span>
      <span class="name">Full Disk Access</span>
      <span class="pill" class:on={fda}>{fda ? "on" : "off"}</span>
    </button>
    <button class="row perm" on:click={() => dispatch("setup", 3)} title={expanded ? "" : `Notifications: ${notesOn ? "on" : "off"}`}>
      <span class="icon">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each BELL_ICON as d}<path {d} />{/each}</svg>
        <span class="mark" class:ok={notesOn} aria-hidden="true"></span>
      </span>
      <span class="name">Notifications</span>
      <span class="pill" class:on={notesOn}>{notesOn ? "on" : "off"}</span>
    </button>
  </div>

  <div class="foot">
    <button class="row help" on:click={() => dispatch("setup", 0)} title={expanded ? "" : "Setup guide"}>
      <span class="icon"><svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each HELP_ICON as d}<path {d} />{/each}</svg></span>
      <span class="name">Setup guide</span>
    </button>
    <button class="row help" on:click={() => dispatch("updates")} title={expanded ? "" : updateWaiting ? "Update available" : "Check for updates"}>
      <span class="icon">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each UPDATE_ICON as d}<path {d} />{/each}</svg>
        {#if updateWaiting}<span class="mark" aria-hidden="true"></span>{/if}
      </span>
      <span class="name">{updateWaiting ? "Update available" : "Check for updates"}</span>
      {#if updateWaiting}<span class="pill warn">new</span>{/if}
    </button>
    <span class="meta">
      <button class="lnk" on:click={() => dispatch("about")}>About</button>{#if version} · <span title={version}>{version}</span>{/if}
    </span>
  </div>
</aside>

<style>
  /* Expanded or collapsed to an icon rail, never gone. Same paper as the
     content, set apart only by one straight hairline that starts below the
     top bar, so the bar runs across the window unbroken. Text clips while the
     width animates rather than reflowing on every frame. */
  .list {
    position: relative; flex: none; height: 100%; overflow: hidden;
    display: flex; flex-direction: column;
    width: 236px;
    transition: width 0.16s ease;
  }
  .list::after {
    content: ""; position: absolute; right: 0; top: var(--topbar-h); bottom: 0; width: 1px; background: var(--rule);
    pointer-events: none;
  }
  /* An icon row is 40px wide; the gutter on each side matches the page. */
  .list.collapsed { width: calc(40px + 2 * var(--gutter)); }

  /* The window's top bar floats over this panel, so the list starts below
     it: a fixed spacer rather than padding, or the list would scroll up
     underneath the transparent bar and show through it. */
  .list::before { content: ""; flex: none; height: var(--topbar-h); }

  .content {
    flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden;
    /* Room above the first row for its count badge, which sits above the
       icon; hiding horizontal overflow clips vertically too. */
    padding: 8px var(--gutter) 10px;
    display: flex; flex-direction: column; gap: 1px;
  }

  .label {
    margin: 12px 0 4px; padding: 0 8px; height: 14px; white-space: nowrap; overflow: hidden;
    font-family: var(--mono); font-size: 10px; font-weight: 400; letter-spacing: 0.08em;
    text-transform: uppercase; color: var(--ink-faint);
  }
  /* Collapsed, section labels leave only a little space: the permissions
     already sit under their own full-width line, and a second, shorter rule
     there read as a stray mark. */
  .collapsed .label { visibility: hidden; height: 4px; margin: 4px 0; }

  .row {
    display: flex; align-items: center; gap: 9px; width: 100%; min-width: 0; height: 30px;
    padding: 0 8px; border-radius: 6px; text-align: left; color: var(--ink-soft);
    white-space: nowrap; transition: background 0.12s, color 0.12s;
  }
  .row:hover { background: var(--rule); color: var(--ink); }
  .row.on { background: var(--ink); color: var(--paper); }


  .icon { position: relative; flex: none; display: grid; place-items: center; width: 24px; height: 24px; }
  .icon svg { fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }

  .name { flex: 1; min-width: 0; font-size: 12.5px; overflow: hidden; text-overflow: ellipsis; }

  /* State is short: a count in the severity's colour, a tick for clean, a
     word only for the rarer states. A fixed width keeps it from moving the
     name beside it as it changes. Never a coloured edge. */
  .state {
    flex: none; width: 38px; display: flex; justify-content: flex-end; align-items: center;
    font-family: var(--mono); font-size: 10.5px; color: var(--ink-soft);
  }
  .state.high { color: var(--danger); font-weight: 700; }
  .state.medium { color: var(--copy); font-weight: 700; }
  .state.low { color: var(--ink-soft); font-weight: 700; }
  .state.review { color: var(--ink); font-weight: 700; }
  .state.clean { color: var(--keep); }
  .state.clean svg { fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
  .state.stale { color: var(--copy); }
  .state.faint { color: var(--ink-faint); }
  .state.dim { opacity: 0.7; }
  .pulse { width: 6px; height: 6px; border-radius: 50%; background: var(--ink); animation: pulse 1.2s ease-in-out infinite; }
  .row.on .state { color: var(--paper); opacity: 0.8; }

  /* Collapsed: the icon carries the state instead. A count for what is to
     review (filled for medium and high so those stand out), a small dot for
     scanning or needs-admin. Expanded, the words say it and these hide. */
  .badge, .mark { display: none; }
  .collapsed .badge, .collapsed .mark { display: grid; }
  .collapsed .name, .collapsed .state, .collapsed .pill, .collapsed .meta { opacity: 0; pointer-events: none; }
  .collapsed .row { gap: 0; padding: 0; justify-content: center; }
  .collapsed .row .name, .collapsed .row .state, .collapsed .row .pill { display: none; }
  .badge {
    position: absolute; top: -5px; right: -8px; min-width: 15px; height: 15px; box-sizing: border-box;
    padding: 0 4px; border-radius: 99px; place-items: center;
    font-family: var(--mono); font-size: 9px; font-weight: 700; line-height: 1;
    background: var(--card); color: var(--ink-soft); border: 1px solid var(--rule-strong);
  }
  .badge.medium { background: var(--copy); color: var(--paper); border-color: transparent; }
  .badge.high { background: var(--danger); color: var(--paper); border-color: transparent; }
  .badge.review { background: var(--ink); color: var(--paper); border-color: transparent; }
  .row.on .badge { box-shadow: 0 0 0 2px var(--ink); }
  .mark {
    position: absolute; top: 0; right: -2px; width: 7px; height: 7px; border-radius: 50%;
    background: var(--ink-faint); box-shadow: 0 0 0 2px var(--paper);
  }
  .mark.ok { background: var(--keep); }
  .mark.scanning { background: var(--ink); animation: pulse 1.2s ease-in-out infinite; }
  .mark.admin { background: transparent; border: 1.5px solid var(--ink-faint); box-sizing: border-box; }
  @keyframes pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.25; } }

  .perms { flex: none; padding: 0 var(--gutter) 8px; border-top: 1px solid var(--rule); overflow: hidden; }
  .pill {
    flex: none; font-family: var(--mono); font-size: 9.5px; text-transform: uppercase; letter-spacing: 0.05em;
    padding: 1px 6px; border-radius: 4px; color: var(--ink-soft); background: var(--rule);
  }
  .pill.on { color: var(--keep); background: var(--keep-bg); }
  .pill.warn { color: var(--copy); background: var(--copy-bg); }

  .foot {
    flex: none; display: flex; flex-direction: column; gap: 2px; padding: 8px var(--gutter) 10px;
    border-top: 1px solid var(--rule); font-size: 11px; color: var(--ink-faint); white-space: nowrap; overflow: hidden;
  }
  .meta { padding: 0 8px; font-family: var(--mono); font-size: 10.5px; overflow: hidden; text-overflow: ellipsis; }
  .collapsed .meta { display: none; }
  .lnk { color: var(--ink); text-align: left; padding: 0; }
  .lnk:hover { text-decoration: underline; text-underline-offset: 2px; }
</style>
