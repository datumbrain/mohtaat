<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import { OpenFullDiskAccess } from "../../wailsjs/go/main/App";
  import { skippedChecks } from "./auditOptions";
  import type { SectionInfo } from "./audit";

  export let sections: SectionInfo[] = [];
  export let fda = false;
  // Only one audit runs at a time; while one does, this panel is dimmed
  // rather than left to fail on the backend.
  export let scanning = false;
  // The last audit's headline numbers, or null before the first one.
  export let last: { at: number; high: number; medium: number; low: number } | null = null;

  // scan carries the mode and the ids ticked under "Checks to run".
  const dispatch = createEventDispatcher<{
    scan: { admin: boolean; checks: string[] };
    recheck: void;
    overview: void;
    export: void;
  }>();

  let admin = false;

  function toggle(id: string) {
    skippedChecks.update((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s, id]));
  }

  $: chosen = sections.filter((s) => !$skippedChecks.includes(s.id)).map((s) => s.id);
  $: adminOnly = sections.filter((s) => s.needsAdmin && chosen.includes(s.id)).length;

  function when(ts: number): string {
    return new Date(ts * 1000).toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
  }
</script>

<div class="landing">
  <section class="new-audit">
    <header class="intro">
      <h1>Know what's running on your Mac.</h1>
      <p>Inspects the places malware hides and says what looks off — read-only, offline.</p>
    </header>

    <div class="modes" class:disabled={scanning}>
      <div class="pair">
        <!-- 1. The audit itself: as you, or with admin rights -->
        <div class="card">
          <h3>Audit</h3>
          <p class="blurb">Choose how it runs. Nothing is changed either way.</p>
          <div class="choices">
            <label class="opt" class:picked={!admin}>
              <input type="radio" name="mode" value={false} bind:group={admin} />
              <span class="opt-body">
                <span class="opt-head"><span class="opt-name">As you</span><span class="tag">No password</span></span>
                <span class="opt-hint">Your processes, launch agents, cron, SSH keys and shell files.</span>
              </span>
            </label>
            <label class="opt" class:picked={admin}>
              <input type="radio" name="mode" value={true} bind:group={admin} />
              <span class="opt-body">
                <span class="opt-head"><span class="opt-name">With admin checks</span><span class="tag dashed">Asks once</span></span>
                <span class="opt-hint">Adds every user's connections, background items, profiles, root cron and system privacy grants.</span>
              </span>
            </label>
          </div>
          <button class="go" disabled={scanning || chosen.length === 0} on:click={() => dispatch("scan", { admin, checks: chosen })}>
            {chosen.length === 0 ? "Choose at least one check" : chosen.length === sections.length ? `Run all ${chosen.length} checks` : `Run ${chosen.length} ${chosen.length === 1 ? "check" : "checks"}`}
          </button>
        </div>

        <!-- 2. The one permission granted in System Settings -->
        <div class="card">
          <h3>Full Disk Access <span class="badge" class:on={fda}>{fda ? "Granted" : "Not granted"}</span></h3>
          <p class="blurb">Optional, granted once in System Settings.</p>
          <p class="body">
            Lets the privacy check read which apps may record the screen, watch the keyboard or control
            other apps. Without it that check reports what it could not see.
          </p>
          <button class="lnk" on:click={() => dispatch("recheck")}>Check again</button>
          <button class="go" on:click={() => OpenFullDiskAccess()}>Open Full Disk Access settings</button>
        </div>
      </div>

      <div class="pair">
        <!-- 3. Back to the last result -->
        <div class="card" class:soon={!last}>
          <h3>Last audit</h3>
          {#if last}
            <p class="blurb">{when(last.at)}</p>
            <p class="tally">
              <b class:high={last.high}>{last.high}</b> high<span class="sep">&nbsp;/&nbsp;</span><b class:medium={last.medium}>{last.medium}</b> medium<span class="sep">&nbsp;/&nbsp;</span><b>{last.low}</b> low
            </p>
            <button class="go" on:click={() => dispatch("overview")}>Open overview</button>
          {:else}
            <p class="blurb">Nothing yet. The first audit shows up here.</p>
            <button class="go" disabled>Open overview</button>
          {/if}
        </div>

        <!-- 4. A report to hand to someone -->
        <div class="card" class:soon={!last}>
          <h3>Export report</h3>
          <p class="blurb">The last audit as Markdown, to share with someone who can help.</p>
          <button class="go" disabled={!last || scanning} on:click={() => dispatch("export")}>Export report…</button>
        </div>
      </div>
    </div>

    <div class="skips" class:disabled={scanning}>
      <div class="skips-head">
        <h4>Checks to run</h4>
        <span class="count">{chosen.length}/{sections.length}</span>
        <span class="grow"></span>
        <button class="lnk" disabled={scanning} on:click={() => skippedChecks.set([])}>All</button>
        <button class="lnk" disabled={scanning} on:click={() => skippedChecks.set(sections.map((s) => s.id))}>None</button>
      </div>
      <div class="skip-grid">
        {#each sections as s (s.id)}
          <label class="skip">
            <input type="checkbox" checked={chosen.includes(s.id)} disabled={scanning} on:change={() => toggle(s.id)} />
            <span class="skip-text">
              <span class="skip-label">{s.title}{#if s.needsAdmin}<span class="adm" title="Sees more with admin checks">admin</span>{/if}</span>
              <span class="skip-hint">{s.description}</span>
            </span>
          </label>
        {/each}
      </div>
      {#if !admin && adminOnly}
        <p class="sub small">{adminOnly} of these {adminOnly === 1 ? "sees" : "see"} more, or only run, with admin checks.</p>
      {/if}
    </div>

    {#if scanning}<p class="sub small">An audit is already running.</p>{/if}
  </section>
</div>

<style>
  /* The auto margins centre the content vertically while it fits, and fall
     back to scrolling from the top when the window is too short for it. */
  .landing { min-height: 100%; padding: 28px 32px; display: flex; flex-direction: column; gap: 22px; }

  .new-audit {
    width: 100%; max-width: 980px; align-self: center; margin: auto 0;
    display: flex; flex-direction: column; align-items: center; gap: 18px; text-align: center;
  }
  /* One line each; the title scales down with the window rather than wrapping. */
  .intro { width: 100%; display: flex; flex-direction: column; align-items: center; gap: 10px; margin-bottom: 6px; }
  .intro h1, .intro p { margin: 0; max-width: 100%; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .intro h1 { font-size: clamp(30px, 5.4vw, 52px); line-height: 1.1; color: var(--ink); }
  .intro p { font-size: 14px; color: var(--ink-soft); }

  /* Two cards to a row, splitting it evenly while each has room to breathe
     and wrapping to a column when it doesn't (the sidebar eats into the
     window, so this goes by the space left, not the window width). */
  .modes { width: 100%; display: flex; flex-direction: column; gap: 16px; }
  .modes.disabled { opacity: 0.45; pointer-events: none; }
  .pair { display: flex; flex-wrap: wrap; gap: 16px; }
  .pair > .card { flex: 1 1 250px; min-width: 0; }

  .card {
    display: flex; flex-direction: column; gap: 12px; padding: 20px; text-align: left;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r);
    animation: rise 0.3s ease both;
  }
  .pair > .card:nth-child(2) { animation-delay: 0.06s; }
  .pair + .pair > .card { animation-delay: 0.1s; }
  /* Nothing to show yet: dimmed and dashed, as dedup marks what isn't there. */
  .card.soon { opacity: 0.6; background: var(--card-sunken); border-style: dashed; }
  h3 { margin: 0; font-size: 22px; line-height: 1.1; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .blurb { margin: -4px 0 0; font-size: 12px; color: var(--ink-soft); }
  .body { margin: 0; font-size: 13px; color: var(--ink); flex: 1; }

  .choices { display: flex; flex-direction: column; gap: 7px; flex: 1; }
  input[type="checkbox"], input[type="radio"] { accent-color: var(--ink); flex: none; margin: 0; }

  /* The picked mode is told apart by an ink outline and a wash, as dedup's
     disk picker is. */
  .opt {
    display: flex; align-items: flex-start; gap: 9px; padding: 8px 10px; cursor: pointer;
    border: 1px solid var(--rule); border-radius: 6px; background: var(--card-sunken);
    transition: border-color 0.12s, background 0.12s;
  }
  .opt:hover { border-color: var(--ink-faint); }
  .opt.picked { border-color: var(--ink); background: var(--link-bg); }
  .opt input { margin-top: 3px; }
  .opt-body { display: flex; flex-direction: column; gap: 3px; flex: 1; min-width: 0; }
  .opt-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .opt-name { font-weight: 550; font-size: 13px; }
  .opt-hint { font-size: 11.5px; color: var(--ink-soft); }

  .go {
    margin-top: auto; padding: 9px 14px; border-radius: 6px; font-weight: 600; font-size: 13px;
    background: var(--accent); color: var(--accent-ink);
  }
  .go:hover:not(:disabled) { opacity: 0.9; }
  .go:disabled { opacity: 0.35; cursor: default; }
  .card.soon .go { background: var(--rule-strong); color: var(--ink-soft); opacity: 1; }

  .lnk { align-self: flex-start; padding: 0; font-size: 12px; color: var(--ink-soft); text-decoration: underline; text-underline-offset: 2px; }
  .lnk:hover:not(:disabled) { color: var(--ink); }
  .lnk:disabled { opacity: 0.4; cursor: default; }

  /* Not a state, so no hue: solid for no password, dashed for the one that asks. */
  .tag {
    font-family: var(--mono); font-size: 9.5px; text-transform: uppercase;
    letter-spacing: 0.06em; padding: 2px 6px; border-radius: 4px; white-space: nowrap;
    border: 1px solid var(--ink); color: var(--ink);
  }
  .tag.dashed { border-style: dashed; color: var(--ink-soft); }
  .badge {
    font-family: var(--mono); font-size: 9.5px; font-weight: 500; text-transform: uppercase;
    letter-spacing: 0.06em; padding: 2px 7px; border-radius: 99px;
    color: var(--ink-soft); background: var(--card-sunken); border: 1px solid var(--rule-strong);
  }
  .badge.on { color: var(--keep); background: var(--keep-bg); border-color: transparent; }

  .tally { margin: 0; flex: 1; font-family: var(--mono); font-size: 13px; color: var(--ink-soft); }
  .tally b { color: var(--ink); font-weight: 700; }
  .tally b.high { color: var(--danger); }
  .tally b.medium { color: var(--copy); }
  .sep { color: var(--ink-faint); }

  /* The title lives inside the box, not on its border. */
  .skips {
    width: 100%; padding: 12px 16px 14px; text-align: left;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r);
    container-type: inline-size;
    display: flex; flex-direction: column; gap: 10px;
  }
  .skips.disabled { opacity: 0.45; }
  .skips-head { display: flex; align-items: baseline; gap: 10px; }
  .skips-head .lnk { align-self: auto; }
  .skips h4 { margin: 0; font-size: 18px; color: var(--ink); }
  .count { font-family: var(--mono); font-size: 11px; color: var(--ink-faint); }
  .grow { flex: 1; }
  /* Thirteen checks read best three to a row on a wide card, two on a
     narrower one, one when it's tight; the column count follows the card's
     own width. */
  .skip-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px 28px; }
  @container (min-width: 820px) { .skip-grid { grid-template-columns: repeat(3, 1fr); } }
  @container (max-width: 520px) { .skip-grid { grid-template-columns: 1fr; } }
  .skip { display: flex; align-items: flex-start; gap: 9px; cursor: pointer; }
  .skip input { margin-top: 2px; }
  .skip-text { display: flex; flex-direction: column; }
  .skip-label { font-size: 12.5px; font-weight: 550; display: flex; align-items: center; gap: 6px; }
  .skip-hint { font-size: 11px; color: var(--ink-faint); }
  .adm {
    font-family: var(--mono); font-size: 9px; font-weight: 400; text-transform: uppercase; letter-spacing: 0.06em;
    padding: 0 4px; border-radius: 3px; border: 1px solid var(--ink-faint); color: var(--ink-soft);
  }

  .sub { margin: 0; color: var(--ink-soft); font-size: 12px; }
  .sub.small { font-size: 11px; color: var(--ink-faint); }
</style>
