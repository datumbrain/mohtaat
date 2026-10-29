<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { shortcut } from "./platform";
  import type { AuditRecord } from "./audit";

  // Pinned/peeking lives in App, which owns both the ⌘B handler and the
  // top-bar toggle; this panel only renders the state it's given. `floating`
  // is the unpinned case: it overlays the content instead of taking a column.
  export let open = true;
  export let floating = false;
  // Release tag shown in the footer, next to the guide and About; empty until
  // the backend answers.
  export let version = "";
  export let history: AuditRecord[] = [];
  export let error = "";
  // The audit running right now. It isn't in history yet — an audit is
  // written there only once it finishes — so it is passed in separately and
  // listed above it.
  export let active: { id: string; admin: boolean; done: number; total: number } | null = null;
  export let selectedId: string | null = null;

  const dispatch = createEventDispatcher<{
    select: string;
    home: void;
    guide: void;
    about: void;
  }>();

  function relTime(iso: string): string {
    const then = new Date(iso).getTime();
    if (Number.isNaN(then)) return "";
    const minutes = Math.floor((Date.now() - then) / 60000);
    if (minutes < 1) return "just now";
    if (minutes < 60) return `${minutes}m ago`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours}h ago`;
    const days = Math.floor(hours / 24);
    if (days < 7) return `${days}d ago`;
    return new Date(iso).toLocaleDateString();
  }

  function label(iso: string): string {
    const d = new Date(iso);
    return isNaN(d.getTime()) ? "Audit" : d.toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
  }

  const highest = (r: AuditRecord) => (r.high ? "high" : r.medium ? "medium" : r.low ? "low" : "clean");

  // An audit that finished while the panel was open is briefly in both
  // places; filtering keeps it from flickering as two rows.
  $: past = history.filter((r) => r.id !== active?.id);
</script>

<aside class="sidebar" class:open class:floating aria-hidden={!open} on:pointerenter on:pointerleave>
  <div class="top">
    <button class="new" on:click={() => dispatch("home")} title="New audit ({shortcut('N')})">
      <svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true">
        <path d="M8 3v10M3 8h10" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
      </svg>
      New audit
    </button>
    <div class="head">
      <h2 class="section-heading">Audits</h2>
      {#if past.length || active}
        <span class="count">{past.length + (active ? 1 : 0)}</span>
      {/if}
    </div>
  </div>

  <div class="content">
    {#if error}
      <p class="error">{error}</p>
    {:else if !active && !past.length}
      <p class="sub">No audits yet.</p>
    {:else}
      <ul class="records">
        <!-- Running now: a filled dot. Finished: a hollow one in the colour
             of its worst finding. -->
        {#if active}
          {@const run = active}
          <li>
            <button
              class="record running"
              class:selected={selectedId === run.id}
              on:click={() => (selectedId === run.id ? dispatch("home") : dispatch("select", run.id))}
            >
              <div class="rtop">
                <span class="dot filled" aria-label="Running"></span>
                <span class="tag" class:admin={run.admin}>{run.admin ? "Admin" : "As you"}</span>
                <span class="grow"></span>
                <span class="sev running">running</span>
              </div>
              <div class="rlabel">Audit in progress</div>
              <div class="rstats mono">{run.done}/{run.total} checks done</div>
            </button>
          </li>
        {/if}

        {#each past as r (r.id)}
          {@const sev = highest(r)}
          <li>
            <button
              class="record"
              class:selected={selectedId === r.id}
              on:click={() => (selectedId === r.id ? dispatch("home") : dispatch("select", r.id))}
            >
              <div class="rtop">
                <span class="dot {sev}" aria-hidden="true"></span>
                <span class="tag" class:admin={r.admin}>{r.admin ? "Admin" : "As you"}</span>
                <span class="grow"></span>
                <span class="sev {sev}">{sev}</span>
              </div>
              <div class="rlabel">{label(r.startedAt)}</div>
              <div class="rstats mono">
                {r.high} high · {r.medium} medium · {r.low} low
              </div>
              <div class="rfoot mono">
                <span>{relTime(r.startedAt)} · {r.checks} checks</span>
                <code class="rid" title={r.id}>#{r.id.slice(-8)}</code>
              </div>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>

  <div class="foot">
    <button class="lnk" on:click={() => dispatch("guide")}>How Mohtaat works</button>
    <span class="meta">
      <button class="lnk" on:click={() => dispatch("about")}>About</button>{#if version} · <span title={version}>{version}</span>{/if}
    </span>
  </div>
</aside>

<style>
  /* Either open at full width or gone, with no rail. The inner
     .content keeps its full width so the panel clips as it slides rather
     than reflowing its contents on every frame; the border collapses too,
     or a 0-width aside still paints a stray hairline. */
  .sidebar {
    flex: none; height: 100%; overflow: hidden;
    display: flex; flex-direction: column;
    width: 0;
    background: var(--card-sunken);
    border-right: 0 solid var(--rule);
    transition: width 0.16s ease;
  }
  .sidebar.open { width: 260px; border-right-width: 1px; }
  /* Peeking: laid over the content rather than beside it, lifted by a shadow. */
  .sidebar.floating { position: absolute; top: 0; left: 0; }
  .sidebar.floating.open { box-shadow: var(--shadow); }

  /* The window's top bar floats over this panel, so the list starts below
     it: a fixed spacer rather than padding, or the list would scroll up
     underneath the transparent bar and show through it. */
  .sidebar::before { content: ""; flex: none; height: var(--topbar-h); }

  /* New audit and the heading stay put; only the audit list scrolls. */
  .top {
    flex: none; width: 260px;
    padding: 4px 12px 0;
    display: flex; flex-direction: column; gap: 10px;
  }
  .content {
    width: 260px; flex: 1; min-height: 0; overflow-y: auto;
    padding: 10px 12px 14px;
    display: flex; flex-direction: column; gap: 10px;
  }

  .head { display: flex; align-items: baseline; gap: 8px; padding: 0 2px 2px; }
  .head h2 { flex: 1; }
  .count { font-family: var(--mono); font-size: 11px; color: var(--ink-faint); }

  /* A quiet link above the heading, as in dedup and Scan PII: it's always
     there, so it needn't shout. */
  .new {
    display: inline-flex; align-items: center; align-self: flex-start; gap: 5px;
    padding: 2px; font-size: 12.5px; color: var(--ink-soft);
  }
  .new:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }

  .sub { margin: 0; padding: 0 2px; color: var(--ink-soft); font-size: 13px; }
  .error { margin: 0; padding: 0 2px; color: var(--danger); font-size: 13px; }

  .foot {
    flex: none; width: 260px; display: flex; flex-direction: column; gap: 2px; padding: 10px 12px 12px;
    border-top: 1px solid var(--rule); font-size: 11px; color: var(--ink-faint); white-space: nowrap;
  }
  .meta { font-family: var(--mono); font-size: 10.5px; overflow: hidden; text-overflow: ellipsis; }
  .lnk { color: var(--ink); text-align: left; padding: 0; }
  .lnk:hover { text-decoration: underline; text-underline-offset: 2px; }

  .records { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }

  /* The selected audit is told apart by an ink outline and a wash, not a
     coloured edge. */
  .record {
    display: flex; flex-direction: column; gap: 2px;
    width: 100%; text-align: left;
    padding: 8px 10px 9px;
    border: 1px solid var(--rule); border-radius: 6px; background: var(--card);
    animation: rise 0.25s ease both;
    transition: border-color 0.12s, background 0.12s;
  }
  .record:hover { border-color: var(--ink-faint); }
  .record.selected { border-color: var(--ink); background: var(--link-bg); }

  .dot {
    flex: none; width: 8px; height: 8px; border-radius: 50%;
    border: 1.5px solid currentColor; background: transparent;
  }
  .dot.filled { background: currentColor; }
  .dot.clean { color: var(--keep); }
  .dot.low { color: var(--link); }
  .dot.medium { color: var(--copy); }
  .dot.high { color: var(--danger); }
  .record.running .dot { color: var(--ink); animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse {
    0%, 100% { opacity: 1; transform: scale(1); }
    50% { opacity: 0.4; transform: scale(1.25); }
  }

  .rtop { display: flex; align-items: center; gap: 6px; }
  .grow { flex: 1; min-width: 0; }
  .rlabel { font-size: 13.5px; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rstats { font-size: 11.5px; color: var(--ink-soft); }
  .rfoot { display: flex; align-items: baseline; gap: 8px; margin-top: 2px; font-size: 10.5px; color: var(--ink-faint); }
  .rid { margin-left: auto; }
  .mono { font-family: var(--mono); }

  /* Not a state, so no hue: Admin is solid, As you outlined. */
  .tag {
    font-family: var(--mono); font-size: 10px; text-transform: uppercase;
    letter-spacing: 0.06em; padding: 2px 6px; border-radius: 4px; white-space: nowrap;
    border: 1px solid var(--ink); color: var(--ink);
  }
  .tag.admin { color: var(--paper); background: var(--ink); }

  .sev {
    font-family: var(--mono); font-size: 10px; font-weight: 700;
    text-transform: uppercase; letter-spacing: 0.03em; white-space: nowrap;
  }
  .sev.running { color: var(--ink); }
  .sev.clean { color: var(--keep); }
  .sev.low { color: var(--link); }
  .sev.medium { color: var(--copy); }
  .sev.high { color: var(--danger); }
</style>
