<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { shortcut } from "./platform";

  // Whether the check list is expanded (icons and names) or collapsed to icons.
  export let pinned = true;
  export let canBack = false;
  export let canForward = false;
  // The scan running now, if any. It shows at the right of the bar, where a
  // browser shows a page loading, rather than as a line across the window.
  export let progress: { done: number; total: number } | null = null;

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
    title="{pinned ? 'Collapse' : 'Expand'} sidebar ({shortcut('B')})"
    aria-label="Expand sidebar"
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

  {#if progress}
    <div
      class="scan"
      role="progressbar"
      aria-label="Scanning"
      aria-valuenow={progress.done}
      aria-valuemin={0}
      aria-valuemax={progress.total}
    >
      <span class="scan-text">Checking {Math.min(progress.done + 1, progress.total)} of {progress.total}</span>
      <span class="track" class:waiting={progress.done === 0}>
        <span style="width:{progress.total ? Math.max(8, Math.round((progress.done / progress.total) * 100)) : 8}%"></span>
      </span>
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
  /* Collapsed: the sidebar column is drawn as an empty slot, not a filled one. */
  .toggle .fill { opacity: 0; }
  .toggle.pinned { color: var(--ink-soft); }
  .toggle.pinned .fill { opacity: 1; }

  .scan {
    margin-left: auto; display: flex; align-items: center; gap: 10px;
    animation: rise 0.2s ease both;
  }
  .scan-text { font-size: 12px; color: var(--ink-soft); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .track { width: 96px; height: 4px; border-radius: 99px; background: var(--rule); overflow: hidden; }
  .track span { display: block; height: 100%; border-radius: 99px; background: var(--ink); transition: width 0.3s ease; }
  /* Before the first check lands (the admin batch can take a few seconds),
     the start of the bar breathes so it never looks stuck. */
  .track.waiting span { animation: breathe 1.2s ease-in-out infinite; }
  @keyframes breathe { 0%, 100% { opacity: 1; } 50% { opacity: 0.3; } }

</style>
