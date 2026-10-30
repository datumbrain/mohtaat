<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { HOME_ICON, iconFor } from "./checkIcons";
  import { isStale, statusOf, type CheckState, type HelperStatus, type SectionInfo } from "./audit";

  // Pinned/peeking lives in App, which owns both the ⌘B handler and the
  // top-bar toggle; this panel only renders the state it's given. `floating`
  // is the unpinned case: it overlays the content instead of taking a column.
  export let open = true;
  export let floating = false;
  export let sections: SectionInfo[] = [];
  export let states: Record<string, CheckState> = {};
  export let ignored: Set<string>;
  // The check whose page is open, or null on the overview.
  export let activeId: string | null = null;
  export let homeActive = false;
  // Checks still waiting in the scan that is running, if any.
  export let pending: Set<string> = new Set();
  export let helper: HelperStatus = "unavailable";
  export let fda = false;
  // Release tag shown in the footer; empty until the backend answers.
  export let version = "";

  // setup opens the setup guide at a step: 1 is the admin helper, 2 Full
  // Disk Access.
  const dispatch = createEventDispatcher<{ home: void; open: string; setup: number; about: void }>();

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
</script>

<aside class="list" class:open class:floating aria-hidden={!open} on:pointerenter on:pointerleave>
  <nav class="content" aria-label="Checks">
    <button class="row home" class:on={homeActive} on:click={() => dispatch("home")}>
      <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each HOME_ICON as d}<path {d} />{/each}</svg>
      <span class="name">Overview</span>
      {#if totalReview}<span class="state review">{totalReview}</span>{/if}
    </button>

    <h2 class="label">Checks</h2>
    {#each sections as s (s.id)}
      {@const st = states[s.id]}
      {@const status = statusOf(st, ignored)}
      <button class="row" class:on={activeId === s.id} on:click={() => dispatch("open", s.id)} title={s.description}>
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">{#each iconFor(s.id) as d}<path {d} />{/each}</svg>
        <span class="name">{s.title}</span>
        {#if pending.has(s.id)}
          <span class="state faint">scanning</span>
        {:else if status.kind === "review"}
          <span class="state {status.sev}" class:dim={isStale(st, now)} title={isStale(st, now) ? "Older than a day" : ""}>{status.n} to review</span>
        {:else if status.kind === "needsAdmin"}
          <span class="state faint">needs admin</span>
        {:else if status.kind === "notScanned"}
          <span class="state faint">not scanned</span>
        {:else if isStale(st, now)}
          <span class="state stale" title="Older than a day">stale</span>
        {:else}
          <span class="state clean">clean</span>
        {/if}
      </button>
    {/each}
  </nav>

  <div class="perms">
    <h2 class="label">Permissions</h2>
    <button class="row perm" on:click={() => dispatch("setup", 1)}>
      <span class="name">Admin helper</span>
      <span class="pill" class:on={helper === "enabled"}>{helperLabel[helper]}</span>
    </button>
    <button class="row perm" on:click={() => dispatch("setup", 2)}>
      <span class="name">Full Disk Access</span>
      <span class="pill" class:on={fda}>{fda ? "on" : "off"}</span>
    </button>
  </div>

  <div class="foot">
    <button class="lnk" on:click={() => dispatch("setup", 0)}>Setup guide</button>
    <span class="meta">
      <button class="lnk" on:click={() => dispatch("about")}>About</button>{#if version} · <span title={version}>{version}</span>{/if}
    </span>
  </div>
</aside>

<style>
  /* Either open at full width or gone. The inner blocks keep their full
     width so the panel clips as it slides rather than reflowing its contents
     on every frame; the border collapses too, or a 0-width aside still paints
     a stray hairline. */
  .list {
    flex: none; height: 100%; overflow: hidden;
    display: flex; flex-direction: column;
    width: 0;
    background: var(--card-sunken);
    border-right: 0 solid var(--rule);
    transition: width 0.16s ease;
  }
  .list.open { width: 280px; border-right-width: 1px; }
  /* Peeking: laid over the content rather than beside it, lifted by a shadow. */
  .list.floating { position: absolute; top: 0; left: 0; z-index: 4; }
  .list.floating.open { box-shadow: var(--shadow); }

  /* The window's top bar floats over this panel, so the list starts below
     it: a fixed spacer rather than padding, or the list would scroll up
     underneath the transparent bar and show through it. */
  .list::before { content: ""; flex: none; height: var(--topbar-h); }

  .content {
    width: 280px; flex: 1; min-height: 0; overflow-y: auto;
    padding: 2px 8px 10px;
    display: flex; flex-direction: column; gap: 1px;
  }

  .label {
    margin: 12px 0 4px; padding: 0 8px;
    font-family: var(--mono); font-size: 10px; font-weight: 400; letter-spacing: 0.08em;
    text-transform: uppercase; color: var(--ink-faint);
  }

  .row {
    display: flex; align-items: center; gap: 9px; width: 100%; min-width: 0;
    padding: 5px 8px; border-radius: 6px; text-align: left; color: var(--ink-soft);
    transition: background 0.12s, color 0.12s;
  }
  .row svg { flex: none; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
  .row:hover { background: var(--rule); color: var(--ink); }
  .row.on { background: var(--ink); color: var(--paper); }
  .row.home { margin-top: 2px; }

  .name { flex: 1; min-width: 0; font-size: 12.5px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

  /* State is a word in the severity's colour, never a coloured edge. */
  .state { flex: none; font-family: var(--mono); font-size: 10.5px; white-space: nowrap; color: var(--ink-soft); }
  .state.high { color: var(--danger); font-weight: 700; }
  .state.medium { color: var(--copy); font-weight: 700; }
  .state.low { color: var(--link); }
  .state.review { color: var(--ink); font-weight: 700; }
  .state.clean { color: var(--keep); }
  .state.stale { color: var(--copy); }
  .state.faint { color: var(--ink-faint); }
  .state.dim { opacity: 0.7; }
  .row.on .state { color: var(--paper); opacity: 0.8; }

  .perms { flex: none; width: 280px; padding: 0 8px 8px; border-top: 1px solid var(--rule); }
  .perm .name { font-size: 12.5px; }
  .pill {
    flex: none; font-family: var(--mono); font-size: 9.5px; text-transform: uppercase; letter-spacing: 0.05em;
    padding: 1px 6px; border-radius: 4px; color: var(--ink-soft); background: var(--rule);
  }
  .pill.on { color: var(--keep); background: var(--keep-bg); }
  .row.on .pill { color: var(--ink); }

  .foot {
    flex: none; width: 280px; display: flex; flex-direction: column; gap: 2px; padding: 10px 16px 12px;
    border-top: 1px solid var(--rule); font-size: 11px; color: var(--ink-faint); white-space: nowrap;
  }
  .meta { font-family: var(--mono); font-size: 10.5px; overflow: hidden; text-overflow: ellipsis; }
  .lnk { color: var(--ink); text-align: left; padding: 0; }
  .lnk:hover { text-decoration: underline; text-underline-offset: 2px; }
</style>
