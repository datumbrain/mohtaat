<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { HOME_ICON, iconFor } from "./checkIcons";
  import type { SectionInfo } from "./audit";

  export let sections: SectionInfo[] = [];
  // The check whose page is open, or null on every other screen.
  export let activeId: string | null = null;
  export let homeActive = false;
  // Checks with something to review, by worst severity and how many items,
  // from the latest audit that covered them. Clean and unscanned checks have
  // no entry and get no mark.
  export let status: Record<string, { sev: "high" | "medium" | "low"; n: number }> = {};

  const dispatch = createEventDispatcher<{ home: void; open: string }>();
</script>

<!-- Always present, pinned or not, like a workspace switcher: the sidebar
     beside it is history, this is the audit's own parts. -->
<nav class="rail" aria-label="Checks">
  <button class="item" class:on={homeActive} on:click={() => dispatch("home")} title="Overview" aria-label="Overview">
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
      {#each HOME_ICON as d}<path {d} />{/each}
    </svg>
  </button>
  <span class="rule" aria-hidden="true"></span>
  {#each sections as s (s.id)}
    <button
      class="item"
      class:on={activeId === s.id}
      on:click={() => dispatch("open", s.id)}
      title={status[s.id] ? `${s.title}: ${status[s.id].n} to review` : s.title}
      aria-label={s.title}
    >
      <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
        {#each iconFor(s.id) as d}<path {d} />{/each}
      </svg>
      {#if status[s.id]}<span class="badge {status[s.id].sev}" aria-hidden="true">{status[s.id].n > 99 ? "99+" : status[s.id].n}</span>{/if}
    </button>
  {/each}
</nav>

<style>
  .rail {
    flex: none; width: 52px; height: 100%; box-sizing: border-box;
    display: flex; flex-direction: column; align-items: center; gap: 6px;
    /* Clears the floating top bar, as the sidebar does. */
    padding: calc(var(--topbar-h) + 4px) 0 12px;
    background: var(--card-sunken);
    overflow-y: auto; scrollbar-width: none;
    position: relative; z-index: 4;
  }
  .rail::-webkit-scrollbar { display: none; }
  /* The hairline starts under the top bar so the window controls sit on one
     unbroken ground. */
  .rail::after {
    content: ""; position: fixed; left: 51px; top: var(--topbar-h); bottom: 0; width: 1px; background: var(--rule);
    pointer-events: none;
  }

  .item {
    position: relative; flex: none; display: grid; place-items: center;
    width: 36px; height: 36px; border-radius: 9px; color: var(--ink-soft);
    transition: background 0.12s, color 0.12s;
  }
  .item svg { fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
  .item:hover { background: var(--rule); color: var(--ink); }
  .item.on { background: var(--ink); color: var(--paper); }

  .rule { flex: none; width: 22px; height: 1px; background: var(--rule-strong); margin: 2px 0; }

  /* How many items to review. Low is a quiet outline; medium and high are
     filled so the ones that matter stand out at a glance. */
  .badge {
    position: absolute; top: -2px; right: -2px; min-width: 16px; height: 16px; box-sizing: border-box;
    padding: 0 4px; border-radius: 99px; display: grid; place-items: center;
    font-family: var(--mono); font-size: 9.5px; font-weight: 700; line-height: 1;
    box-shadow: 0 0 0 2px var(--card-sunken);
  }
  .item.on .badge { box-shadow: 0 0 0 2px var(--ink); }
  .badge.low { background: var(--card); color: var(--ink-soft); border: 1px solid var(--rule-strong); }
  .badge.medium { background: var(--copy); color: var(--paper); }
  .badge.high { background: var(--danger); color: var(--paper); }
</style>
