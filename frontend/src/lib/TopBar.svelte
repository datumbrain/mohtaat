<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { shortcut } from "./platform";

  // What the last audit found, by severity, after reviewed items are taken
  // out. Kept local so the bar doesn't reach back into App for types.
  type Tallies = { checks: number; high: number; medium: number; low: number };

  // Whether the sidebar is pinned open (docked) rather than peek-on-hover.
  export let pinned = true;
  export let canBack = false;
  export let canForward = false;
  export let tallies: Tallies | null = null;

  const dispatch = createEventDispatcher<{ toggle: void; back: void; forward: void }>();
</script>

<!-- macOS hands us an inset titlebar with nothing in it but the traffic
     lights, so this bar is the window's chrome: it reserves their room on the
     left, drags the window everywhere that isn't a control, and is the one
     strip present on every view. -->
<header class="topbar" style="--wails-draggable:drag">
  <button
    class="toggle"
    class:pinned
    on:click={() => dispatch("toggle")}
    title="{pinned ? 'Unpin' : 'Pin'} sidebar ({shortcut('B')})"
    aria-label="Pin sidebar"
    aria-pressed={pinned}
    style="--wails-draggable:no-drag"
  >
    <!-- A panel-left glyph: the frame is the window, the filled column is the
         sidebar, so the icon reads as on/off without a second state icon. -->
    <svg viewBox="0 0 16 16" width="19" height="19" aria-hidden="true">
      <rect
        x="1.75" y="2.75" width="12.5" height="10.5" rx="2.25"
        fill="none" stroke="currentColor" stroke-width="1.2"
      />
      <path d="M6.25 3v10" stroke="currentColor" stroke-width="1.2" />
      <rect class="fill" x="2.4" y="3.4" width="3.85" height="9.2" fill="currentColor" />
    </svg>
  </button>

  <div class="nav">
    <button
      class="arrow"
      on:click={() => dispatch("back")}
      disabled={!canBack}
      title="Back"
      aria-label="Back"
      style="--wails-draggable:no-drag"
    >
      <svg viewBox="0 0 16 16" width="17" height="17" aria-hidden="true">
        <path
          d="M10 3.5 5.5 8l4.5 4.5" fill="none" stroke="currentColor"
          stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"
        />
      </svg>
    </button>
    <button
      class="arrow"
      on:click={() => dispatch("forward")}
      disabled={!canForward}
      title="Forward"
      aria-label="Forward"
      style="--wails-draggable:no-drag"
    >
      <svg viewBox="0 0 16 16" width="17" height="17" aria-hidden="true">
        <path
          d="M6 3.5 10.5 8 6 12.5" fill="none" stroke="currentColor"
          stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"
        />
      </svg>
    </button>
  </div>

  <span class="grow"></span>

  {#if tallies}
    <!-- Every number here is measured, so every number here is monospace. -->
    <div class="measure">
      <span><b>{tallies.checks}</b> checks</span>
      <span class="sep">/</span>
      <span><b class:high={tallies.high}>{tallies.high}</b> high</span>
      <span class="sep">/</span>
      <span><b class:medium={tallies.medium}>{tallies.medium}</b> medium</span>
      <span class="sep">/</span>
      <span><b>{tallies.low}</b> low</span>
    </div>
  {/if}
</header>

<style>
  .topbar {
    position: absolute; top: 0; left: 0; right: 0; z-index: 5;
    display: flex; align-items: center; gap: 10px;
    height: var(--topbar-h);
    padding-left: var(--traffic);
    padding-right: 14px;
    /* No rule and no fill: the bar is the top of the window, not a strip
       laid on it. The traffic lights sit on the same ground as everything
       below them. */
    background: transparent;
  }

  .grow { flex: 1; min-width: 0; }

  /* Back/forward sit with the sidebar toggle as one cluster of window
     controls, tucked in against it rather than spread across the bar. */
  .nav { display: flex; align-items: center; gap: 2px; margin-left: -2px; }
  .arrow {
    flex: none; display: flex; align-items: center; justify-content: center;
    width: 27px; height: 27px; border-radius: 6px;
    color: var(--ink-faint);
  }
  .arrow:hover:not(:disabled) { color: var(--ink); background: var(--rule); }
  .arrow:disabled { opacity: 0.32; cursor: default; }

  .toggle {
    flex: none; display: flex; align-items: center; justify-content: center;
    width: 29px; height: 29px; border-radius: 6px;
    color: var(--ink-faint);
  }
  .toggle:hover { color: var(--ink); background: var(--rule); }
  /* Unpinned: the sidebar column is drawn as an empty slot, not a filled one. */
  .toggle .fill { opacity: 0; }
  .toggle.pinned { color: var(--ink-soft); }
  .toggle.pinned .fill { opacity: 1; }

  .measure {
    display: flex; align-items: center; gap: 8px; min-width: 0;
    font-family: var(--mono); font-size: 12px; color: var(--ink-soft);
    white-space: nowrap; overflow: hidden;
  }
  .measure b { color: var(--ink); font-weight: 700; }
  .measure b.high { color: var(--danger); }
  .measure b.medium { color: var(--copy); }
  .sep { color: var(--ink-faint); }
</style>
