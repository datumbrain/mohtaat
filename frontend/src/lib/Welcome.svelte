<script lang="ts">
  import { createEventDispatcher, onMount } from "svelte";
  import { HasFullDiskAccess, OpenFullDiskAccess } from "../../wailsjs/go/main/App";
  import Monogram from "./Monogram.svelte";

  // finish fires once, whether the guide was completed or skipped; scan says
  // whether to go straight into the first audit.
  const dispatch = createEventDispatcher<{ finish: { scan: boolean } }>();

  const LAST = 2;
  let step = 0;
  let fda = false;

  async function recheck() {
    try {
      fda = await HasFullDiskAccess();
    } catch {
      fda = false;
    }
  }
  onMount(recheck);

  function next() {
    if (step === LAST) dispatch("finish", { scan: true });
    else step++;
  }
</script>

<div class="welcome">
  <div class="drag" style="--wails-draggable:drag"></div>
  <div class="body">
    {#if step === 0}
      <div class="page hero">
        <Monogram class="mark" />
        <h1>Know what's running<br />on your Mac.</h1>
        <p class="lead">
          <b>Mohtaat</b> means <i>cautious</i>. In under a minute it inspects the places malware hides,
          and tells you in plain words what looks off.
        </p>
        <div class="vows">
          <div><b>Read-only</b><span>Changes nothing, ever</span></div>
          <div><b>Offline</b><span>Nothing leaves this Mac</span></div>
          <div><b>No telemetry</b><span>No accounts, no tracking</span></div>
        </div>
      </div>
    {:else if step === 1}
      <div class="page">
        <h2>What it asks for</h2>
        <p class="lead">Two optional permissions. The audit works without them, but sees less.</p>
        <div class="perm">
          <b>Administrator password <span class="st">Optional · asked per audit</span></b>
          <p>
            Pick <i>With admin checks</i> under New audit and macOS shows its own password dialog once. Mohtaat never
            sees your password.
          </p>
          <p class="unl">
            Unlocks the all-user network view, login and background items, configuration profiles, root
            cron and system privacy grants.
          </p>
        </div>
        <div class="perm">
          <b>Full Disk Access <span class="st" class:on={fda}>{fda ? "Granted" : "Not granted"}</span></b>
          <p>Lets Mohtaat read the privacy database to list which apps can record your screen or watch your keyboard.</p>
          <p class="act">
            <button class="lnk" on:click={() => OpenFullDiskAccess()}>Open Full Disk Access settings</button>
            <span class="sep">·</span>
            <button class="lnk" on:click={recheck}>Check again</button>
          </p>
        </div>
        <div class="perm">
          <b>Nothing else <span class="st on">Guaranteed</span></b>
          <p>
            No network access, no files modified, no processes touched. Every command is a fixed, read-only
            inspection; <code>docs/checks.md</code> lists them all.
          </p>
        </div>
      </div>
    {:else}
      <div class="page">
        <h2>Do and don't</h2>
        <p class="lead">A finding is a question, not a verdict.</p>
        <div class="dd">
          <div class="col">
            <h3>Do</h3>
            <ul>
              <li>Start with <span class="tag high">high</span> findings, then <span class="tag medium">medium</span>.</li>
              <li>Ask <i>"do I recognise this?"</i> If yes, press <b>Mark as reviewed</b>.</li>
              <li>Audit again after installing software, or if the Mac feels off. <span class="new">new</span> marks what changed.</li>
              <li>Export a report before asking someone for help.</li>
              <li>Include admin checks for the full picture.</li>
            </ul>
          </div>
          <div class="col">
            <h3>Don't</h3>
            <ul>
              <li>Panic over low or informational items. They are context.</li>
              <li>Delete something only because it's flagged. Search its name first.</li>
              <li>Touch anything signed by Apple, or under <code>/System</code>.</li>
              <li>Read "clean" as "safe". This is triage, not antivirus.</li>
              <li>Grant permissions to apps you don't recognise.</li>
            </ul>
          </div>
        </div>
      </div>
    {/if}
  </div>

  <div class="foot">
    <button class="lnk skip" on:click={() => dispatch("finish", { scan: false })}>
      {step === LAST ? "" : "Skip"}
    </button>
    <div class="dots">
      {#each [0, 1, 2] as i}<span class:on={i === step}></span>{/each}
    </div>
    <div class="nav">
      {#if step > 0}<button class="btn" on:click={() => step--}>Back</button>{/if}
      <button class="btn primary" on:click={next}>
        {step === LAST ? "Run first audit" : "Continue"}
      </button>
    </div>
  </div>
</div>

<style>
  .welcome {
    position: fixed; inset: 0; z-index: 60; display: flex; flex-direction: column;
    background: var(--paper);
  }
  /* The guide covers the top bar, so it carries its own strip to drag the
     window by. */
  .drag { flex: none; height: var(--topbar-h); }
  .body { flex: 1; min-height: 0; overflow-y: auto; display: grid; place-items: center; padding: 0 24px 8px; }
  .page { width: min(600px, 100%); display: flex; flex-direction: column; gap: 12px; animation: rise 0.3s ease both; }
  .hero { align-items: center; text-align: center; }
  .hero :global(.mark) { height: 80px; width: auto; }

  h1 { margin: 6px 0 0; font-size: 40px; line-height: 1.08; }
  h2 { margin: 0; font-size: 30px; line-height: 1.1; }
  h3 { margin: 0 0 8px; font-size: 22px; line-height: 1.1; }
  .lead { margin: 0; font-size: 14px; color: var(--ink-soft); }

  .vows { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; width: 100%; margin-top: 8px; }
  .vows div {
    display: flex; flex-direction: column; gap: 2px; padding: 10px 12px; text-align: left;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r);
  }
  .vows b { font-size: 12.5px; }
  .vows span { font-size: 11.5px; color: var(--ink-soft); }

  .perm {
    display: flex; flex-direction: column; gap: 4px; padding: 11px 14px;
    background: var(--card); border: 1px solid var(--rule); border-radius: var(--r);
  }
  .perm b { font-size: 13px; }
  .perm p { margin: 0; font-size: 12.5px; color: var(--ink-soft); }
  .perm .unl { font-size: 12px; color: var(--ink-faint); }
  .act { margin-top: 2px !important; display: flex; gap: 6px; align-items: baseline; }
  .sep { color: var(--ink-faint); }
  .st {
    margin-left: 6px; font-family: var(--mono); font-size: 9.5px; font-weight: 500; text-transform: uppercase;
    letter-spacing: 0.05em; padding: 2px 6px; border-radius: 4px; color: var(--ink-soft); background: var(--card-sunken);
  }
  .st.on { color: var(--keep); background: var(--keep-bg); }
  code { font-family: var(--mono); font-size: 11.5px; color: var(--ink); background: var(--link-bg); padding: 1px 5px; border-radius: 4px; }

  .dd { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .col { padding: 14px 16px; background: var(--card); border: 1px solid var(--rule); border-radius: var(--r); }
  .col ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .col li { font-size: 12.5px; line-height: 1.5; color: var(--ink-soft); }
  .col li b, .col li i { color: var(--ink); }

  .tag {
    font-family: var(--mono); font-size: 10px; text-transform: uppercase;
    letter-spacing: 0.03em; padding: 1px 5px; border-radius: 4px; white-space: nowrap;
  }
  .tag.high { color: var(--danger); background: var(--danger-bg); }
  .tag.medium { color: var(--copy); background: var(--copy-bg); }
  .new {
    font-family: var(--mono); font-size: 9.5px; font-weight: 700; text-transform: uppercase;
    letter-spacing: 0.06em; padding: 0 4px; border-radius: 4px; border: 1px solid var(--ink); color: var(--ink);
  }

  .lnk { color: var(--ink); font-size: 12.5px; text-decoration: underline; text-underline-offset: 2px; padding: 0; }

  .foot {
    display: grid; grid-template-columns: 1fr auto 1fr; align-items: center; gap: 12px;
    padding: 14px 24px 18px;
  }
  .skip { justify-self: start; color: var(--ink-faint); }
  .dots { display: flex; gap: 6px; }
  .dots span { width: 7px; height: 7px; border-radius: 50%; background: var(--rule-strong); transition: background 0.2s, width 0.2s; }
  .dots span.on { background: var(--ink); width: 18px; border-radius: 99px; }
  .nav { justify-self: end; display: flex; gap: 8px; }
  .btn { padding: 7px 14px; border-radius: 6px; font-weight: 550; border: 1px solid var(--rule-strong); color: var(--ink-soft); }
  .btn:hover { color: var(--ink); border-color: var(--ink-faint); }
  .btn.primary { background: var(--accent); color: var(--accent-ink); border: none; }
  .btn.primary:hover { opacity: 0.9; }

  @media (max-width: 640px) {
    .dd, .vows { grid-template-columns: 1fr; }
  }
</style>
