<script lang="ts">
  import { createEventDispatcher, onDestroy, onMount } from "svelte";
  import { InstallHelper, OpenFullDiskAccess, OpenLoginItems, Permissions, RemoveHelper } from "../../wailsjs/go/main/App";
  import Monogram from "./Monogram.svelte";
  import type { HelperStatus } from "./audit";

  // Opened at a step: 0 intro, 1 admin helper, 2 Full Disk Access, 3 first
  // scan. Both permission steps can be skipped.
  export let step = 0;

  // finish fires once, however the guide is left; scan says whether to scan
  // every check now. perms keeps the app's own view of the permissions in step
  // with what the guide sees.
  const dispatch = createEventDispatcher<{
    finish: { scan: boolean };
    perms: { helper: HelperStatus; fullDiskAccess: boolean };
  }>();

  const LAST = 3;
  let helper: HelperStatus = "unavailable";
  let fda = false;
  let busy = false;
  let error = "";

  async function poll() {
    try {
      const p = await Permissions();
      helper = p.helper as HelperStatus;
      fda = p.fullDiskAccess;
      dispatch("perms", { helper, fullDiskAccess: fda });
    } catch {
      // Keep the last answer; the next poll tries again.
    }
  }

  // Granting happens in System Settings, outside the app, so the permission
  // steps look again every two seconds and turn green on their own.
  let timer: ReturnType<typeof setInterval> | undefined;
  $: polling = step === 1 || step === 2;
  $: {
    clearInterval(timer);
    timer = polling ? setInterval(poll, 2000) : undefined;
  }
  onMount(poll);
  onDestroy(() => clearInterval(timer));

  async function install() {
    busy = true;
    error = "";
    try {
      helper = (await InstallHelper()) as HelperStatus;
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  async function remove() {
    error = "";
    try {
      await RemoveHelper();
    } catch (e) {
      error = String(e);
    }
    poll();
  }

  function go(to: number) {
    error = "";
    step = to;
  }

  const helperText: Record<HelperStatus, string> = {
    enabled: "On",
    requiresApproval: "Waiting for approval",
    notRegistered: "Not installed",
    unavailable: "Not available here",
  };
</script>

<div class="setup">
  <div class="drag" style="--wails-draggable:drag"></div>
  <div class="body">
    {#if step === 0}
      <div class="page hero">
        <Monogram class="mark" />
        <h1>Know what's running<br />on your Mac.</h1>
        <p class="lead">
          <b>Mohtaat</b> means <i>cautious</i>. It inspects the places malware hides, keeps the result
          current, and tells you in plain words what looks off.
        </p>
        <div class="vows">
          <div><b>Read-only</b><span>Changes nothing, ever</span></div>
          <div><b>Offline</b><span>Nothing leaves this Mac</span></div>
          <div><b>No telemetry</b><span>No accounts, no tracking</span></div>
        </div>
        <p class="hint">Two optional permissions follow. Each can be skipped and set up later from the check list.</p>
      </div>
    {:else if step === 1}
      <div class="page">
        <p class="kicker">Step 1 of 3</p>
        <h2>Admin helper <span class="st" class:on={helper === "enabled"}>{helperText[helper]}</span></h2>
        <p class="lead">
          A small helper that runs the checks as administrator, so they never ask for your password, and
          keeps watching in the background. You approve it once in System Settings.
        </p>
        <div class="perm">
          <b>What it unlocks</b>
          <p>Every user's network connections, login and background items, configuration profiles, root cron jobs and system privacy grants.</p>
        </div>
        <div class="perm">
          <b>What it does in the background</b>
          <p>
            Looks at network connections and running programs every minute, and at everything else every
            five, even while Mohtaat is closed. When something new and high-risk shows up, you get a
            notification. Opening the app shows what changed.
          </p>
        </div>
        <div class="perm">
          <b>What it can't do</b>
          <p>
            Change anything. It only reads, keeps its results on this Mac, and answers only Mohtaat, signed by
            Datum Brain, run by an administrator.
          </p>
        </div>
        {#if helper === "enabled"}
          <p class="act">
            <span class="ok">Installed and approved.</span>
            <button class="lnk" on:click={remove}>Remove helper</button>
          </p>
        {:else if helper === "requiresApproval"}
          <p class="act">
            <span>Turn on <b>Mohtaat</b> under <i>Allow in the Background</i> in Login Items. This step turns green on its own.</span>
            <button class="lnk" on:click={() => OpenLoginItems()}>Open Login Items</button>
          </p>
        {:else if helper === "notRegistered"}
          <p class="act">
            <button class="btn primary" disabled={busy} on:click={install}><span class="swap"><span aria-hidden={!(busy)}>Installing…</span><span aria-hidden={busy}>Install helper</span></span></button>
            <span class="faint">Opens System Settings to approve it.</span>
          </p>
        {:else}
          <p class="act faint">
            The helper ships inside the installed app and needs macOS 13 or later. Without it, admin checks are
            skipped; any check's page can still run them once with your password.
          </p>
        {/if}
        {#if error}<p class="err">{error}</p>{/if}
      </div>
    {:else if step === 2}
      <div class="page">
        <p class="kicker">Step 2 of 3</p>
        <h2>Full Disk Access <span class="st" class:on={fda}>{fda ? "Granted" : "Not granted"}</span></h2>
        <p class="lead">
          Lets Mohtaat read the privacy database, to list which apps can record your screen, watch your
          keyboard or control other apps.
        </p>
        <div class="perm">
          <b>How</b>
          <p>
            In System Settings → Privacy &amp; Security → Full Disk Access, turn on <b>Mohtaat</b>. If the
            privacy check still cannot read the system database with the admin helper on, add
            <code>mohtaatd</code> there too.
          </p>
        </div>
        <p class="act">
          {#if fda}
            <span class="ok">Granted.</span>
          {:else}
            <button class="btn primary" on:click={() => OpenFullDiskAccess()}>Open settings</button>
            <span class="faint">This step turns green on its own once granted.</span>
          {/if}
        </p>
      </div>
    {:else}
      <div class="page">
        <p class="kicker">Step 3 of 3</p>
        <h2>First scan</h2>
        <p class="lead">Every check runs in the background and the overview fills in as each one finishes.</p>
        <div class="dd">
          <div class="col">
            <h3>Do</h3>
            <ul>
              <li>Start with <span class="tag high">high</span> findings, then <span class="tag medium">medium</span>.</li>
              <li>Ask <i>"do I recognise this?"</i> If yes, press <b>Mark as reviewed</b>.</li>
              <li>Watch for <span class="new">new</span>: it marks what changed since a check last ran.</li>
              <li>Export a report before asking someone for help.</li>
            </ul>
          </div>
          <div class="col">
            <h3>Don't</h3>
            <ul>
              <li>Panic over low or informational items. They are context.</li>
              <li>Delete something only because it's flagged. Search its name first.</li>
              <li>Touch anything signed by Apple, or under <code>/System</code>.</li>
              <li>Read "clean" as "safe". This is triage, not antivirus.</li>
            </ul>
          </div>
        </div>
      </div>
    {/if}
  </div>

  <div class="foot">
    <button class="lnk skip" on:click={() => dispatch("finish", { scan: false })}>
      {step === 0 ? "Skip setup" : "Close"}
    </button>
    <div class="dots">
      {#each [0, 1, 2, 3] as i}<button class:on={i === step} on:click={() => go(i)} aria-label="Step {i}"></button>{/each}
    </div>
    <div class="nav">
      {#if step > 0}<button class="btn" on:click={() => go(step - 1)}>Back</button>{/if}
      {#if step === LAST}
        <button class="btn primary" on:click={() => dispatch("finish", { scan: true })}>Scan now</button>
      {:else}
        <button class="btn primary" on:click={() => go(step + 1)}>
          <span class="swap"><span aria-hidden={!((step === 1 && helper !== "enabled") || (step === 2 && !fda))}>Skip for now</span><span aria-hidden={(step === 1 && helper !== "enabled") || (step === 2 && !fda)}>Continue</span></span>
        </button>
      {/if}
    </div>
  </div>
</div>

<style>
  .setup {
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
  h2 { margin: 0; font-size: 30px; line-height: 1.1; display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  h3 { margin: 0 0 8px; font-size: 22px; line-height: 1.1; }
  .lead { margin: 0; font-size: 14px; color: var(--ink-soft); }
  .hint { margin: 6px 0 0; font-size: 12.5px; color: var(--ink-faint); }
  .kicker { margin: 0; font-family: var(--mono); font-size: 10.5px; letter-spacing: 0.08em; text-transform: uppercase; color: var(--ink-faint); }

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
  .act { margin: 4px 0 0; display: flex; gap: 10px; align-items: center; flex-wrap: wrap; font-size: 12.5px; color: var(--ink-soft); }
  .faint { color: var(--ink-faint); font-size: 12.5px; }
  .ok { color: var(--keep); font-weight: 600; }
  .err { margin: 0; font-size: 12.5px; color: var(--danger); }
  .st {
    font-family: var(--mono); font-size: 10px; font-weight: 400; text-transform: uppercase;
    letter-spacing: 0.05em; padding: 2px 7px; border-radius: 4px; color: var(--ink-soft); background: var(--card-sunken);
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
  .dots button { width: 7px; height: 7px; padding: 0; border-radius: 50%; background: var(--rule-strong); transition: background 0.2s, width 0.2s; }
  .dots button.on { background: var(--ink); width: 18px; border-radius: 99px; }
  .nav { justify-self: end; display: flex; gap: 8px; }
  .btn { padding: 7px 14px; border-radius: 6px; font-weight: 550; border: 1px solid var(--rule-strong); color: var(--ink-soft); }
  .btn:not(.primary):hover:not(:disabled) { color: var(--ink); border-color: var(--ink-faint); }
  .btn:disabled { opacity: 0.5; cursor: default; }
  .btn.primary { background: var(--accent); color: var(--accent-ink); border: none; }
  .btn.primary:hover:not(:disabled) { opacity: 0.9; }

  @media (max-width: 640px) {
    .dd, .vows { grid-template-columns: 1fr; }
  }
</style>
