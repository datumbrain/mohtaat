<script lang="ts">
  import { createEventDispatcher, onDestroy, onMount } from "svelte";
  import {
    InstallHelper,
    MoveToApplications,
    OpenFullDiskAccess,
    OpenLoginItems,
    OpenNotificationSettings,
    Permissions,
    RemoveHelper,
    RequestNotifications,
    RevealApp,
    RevealHelper,
    SetKeepRunning,
  } from "../../wailsjs/go/main/App";
  import Monogram from "./Monogram.svelte";
  import { fdaDone, type Permissions as Perms } from "./audit";

  // Opened at a step: 0 intro, 1 admin helper, 2 Full Disk Access,
  // 3 notifications, 4 first scan. Every permission step can be skipped.
  export let step = 0;

  // finish fires once, however the guide is left; scan says whether to scan
  // every check now. perms keeps the app's own view of the permissions in step
  // with what the guide sees.
  const dispatch = createEventDispatcher<{ finish: { scan: boolean }; perms: Perms }>();

  const LAST = 4;
  let p: Perms = {
    helper: "unavailable",
    fullDiskAccess: false,
    helperFullDiskAccess: null,
    notifications: "unavailable",
    keepRunning: false,
    location: { path: "", ok: true, diskImage: false, translocated: false },
  };
  let busy = false;
  let error = "";
  let scanNow = true;

  async function poll() {
    try {
      p = (await Permissions()) as Perms;
      dispatch("perms", p);
    } catch {
      // Keep the last answer; the next poll tries again.
    }
  }

  // Granting happens in System Settings, outside the app, so the permission
  // steps look again every two seconds and turn green on their own.
  let timer: ReturnType<typeof setInterval> | undefined;
  $: polling = step < LAST;
  $: {
    clearInterval(timer);
    timer = polling ? setInterval(poll, 2000) : undefined;
  }
  onMount(poll);
  onDestroy(() => clearInterval(timer));

  async function attempt(fn: () => Promise<unknown>) {
    busy = true;
    error = "";
    try {
      await fn();
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
      poll();
    }
  }

  const install = () => attempt(() => InstallHelper());
  const remove = () => attempt(() => RemoveHelper());
  // Quits and reopens from Applications on success.
  const move = () => attempt(() => MoveToApplications());
  const allowNotes = () => attempt(() => RequestNotifications());
  const keepRunning = (on: boolean) => attempt(() => SetKeepRunning(on));

  // The program that needs Full Disk Access: the helper while it is on.
  $: fdaForHelper = p.helper === "enabled";
  // Opens the Full Disk Access list and, beside it, a Finder window on what
  // has to be dragged into it.
  const openFda = () =>
    attempt(async () => {
      await OpenFullDiskAccess();
      await (fdaForHelper ? RevealHelper() : RevealApp());
    });

  function go(to: number) {
    error = "";
    step = to;
  }

  $: fda = fdaDone(p);
  $: notesOn = p.notifications === "authorized" || p.notifications === "provisional";
  // Whether anything on the step was set up, which turns "Skip for now" into
  // "Continue". The notifications step has two choices; either one counts.
  $: stepDone = step === 1 ? p.helper === "enabled" : step === 2 ? fda : step === 3 ? notesOn || p.keepRunning : true;

  const helperText: Record<Perms["helper"], string> = {
    enabled: "On",
    requiresApproval: "Waiting for approval",
    notRegistered: "Not installed",
    unavailable: "Not available here",
  };
  const notesText: Record<Perms["notifications"], string> = {
    authorized: "Allowed",
    provisional: "Allowed quietly",
    denied: "Off",
    notDetermined: "Not asked yet",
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
        {#if !p.location.ok}
          <div class="perm move">
            <b>Move Mohtaat to Applications first</b>
            <p>
              {#if p.location.diskImage}
                Mohtaat is running from the disk image.
              {:else if p.location.translocated}
                macOS is running a temporary copy of Mohtaat, because it was opened where it was downloaded.
              {:else}
                Mohtaat is running from <code>{p.location.path}</code>.
              {/if}
              The helper and the menu bar icon are tied to where Mohtaat lives, so they stop working if that
              copy goes away.
            </p>
            <p class="act">
              <button class="btn primary" disabled={busy} on:click={move}>Move to Applications</button>
              <span class="faint">Mohtaat reopens from there.</span>
            </p>
          </div>
        {/if}
        {#if error && step === 0}<p class="err">{error}</p>{/if}
        <p class="hint">Three optional permissions follow. Each can be skipped and set up later from the sidebar.</p>
      </div>
    {:else if step === 1}
      <div class="page">
        <p class="kicker">Step 1 of 4</p>
        <h2>Admin helper <span class="st" class:on={p.helper === "enabled"}>{helperText[p.helper]}</span></h2>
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
            Watches programs start, stop and connect as it happens, and reruns every check every one to five
            minutes, even while Mohtaat is closed. Opening the app shows what changed.
          </p>
        </div>
        <div class="perm">
          <b>What it can't do</b>
          <p>
            Change anything. It only reads, keeps its results on this Mac, and answers only Mohtaat, signed by
            Datum Brain, run by an administrator.
          </p>
        </div>
        {#if p.helper === "enabled"}
          <p class="act">
            <span class="ok">Installed and approved.</span>
            <button class="lnk" on:click={remove}>Remove helper</button>
          </p>
        {:else if !p.location.ok}
          <p class="act faint">
            Move Mohtaat to Applications first; the helper runs from there.
            <button class="lnk" on:click={() => go(0)}>Back to the start</button>
          </p>
        {:else if p.helper === "requiresApproval"}
          <p class="act">
            <span>Turn on <b>Mohtaat</b> under <i>Allow in the Background</i> in Login Items. This step turns green on its own.</span>
            <button class="lnk" on:click={() => OpenLoginItems()}>Open Login Items</button>
          </p>
        {:else if p.helper === "notRegistered"}
          <p class="act">
            <button class="btn primary" disabled={busy} on:click={install}><span class="swap"><span aria-hidden={!busy}>Installing…</span><span aria-hidden={busy}>Install helper</span></span></button>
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
        <p class="kicker">Step 2 of 4</p>
        <h2>Full Disk Access <span class="st" class:on={fda}>{fda ? "Granted" : "Not granted"}</span></h2>
        <p class="lead">
          Lets Mohtaat read the privacy database, to list which apps can record your screen, watch your
          keyboard or control other apps.
          {#if fdaForHelper}
            The admin helper reads it, so the helper is what needs access; the app itself does not.
          {:else}
            Without the admin helper, the app reads it itself, so the app needs access. Once the helper is on,
            the helper needs it instead.
          {/if}
        </p>
        <div class="grants">
          <div class="grant">
            {#if fdaForHelper}
              <span class="gname"><b class="mono">mohtaatd</b><span class="faint">The admin helper, inside Mohtaat.app</span></span>
              {#if p.helperFullDiskAccess === null}
                <span class="st">Asking…</span>
              {:else}
                <span class="st" class:on={p.helperFullDiskAccess}>{p.helperFullDiskAccess ? "Granted" : "Not granted"}</span>
              {/if}
            {:else}
              <span class="gname"><b>Mohtaat</b><span class="faint">The app</span></span>
              <span class="st" class:on={p.fullDiskAccess}>{p.fullDiskAccess ? "Granted" : "Not granted"}</span>
            {/if}
          </div>
        </div>
        {#if !fda}
          <div class="perm">
            <b>How</b>
            <ol class="steps">
              <li>Press <b>Open settings</b>. System Settings opens on Full Disk Access, with a Finder window beside it.</li>
              {#if fdaForHelper}
                <li>
                  Drag <code>mohtaatd</code> from Finder into the list. macOS only lists programs that were added
                  to it. Make sure its switch is on.
                </li>
              {:else}
                <li>
                  Drag <b>Mohtaat</b> from Finder into the list, or press <b>+</b> and pick it in Applications. macOS
                  only lists apps that were added to it. Make sure its switch is on.
                </li>
                <li>If macOS offers to quit and reopen Mohtaat, <b>Later</b> is fine.</li>
              {/if}
            </ol>
          </div>
        {/if}
        <p class="act">
          {#if fda}
            <span class="ok">Granted.</span>
          {:else}
            <button class="btn primary" disabled={busy} on:click={openFda}>Open settings</button>
            <span class="faint">This step turns green on its own once granted.</span>
          {/if}
        </p>
        {#if error}<p class="err">{error}</p>{/if}
      </div>
    {:else if step === 3}
      <div class="page">
        <p class="kicker">Step 3 of 4</p>
        <h2>Notifications <span class="st" class:on={notesOn}>{notesText[p.notifications]}</span></h2>
        <p class="lead">
          Mohtaat tells you when something new and high-risk turns up: a finding from the background checks,
          or a suspicious program starting. Nothing else, so it stays worth reading.
        </p>
        <p class="act">
          {#if notesOn}
            <span class="ok">Allowed.</span>
          {:else if p.notifications === "denied"}
            <span>Notifications are turned off for Mohtaat.</span>
            <button class="lnk" on:click={() => OpenNotificationSettings()}>Open Notification settings</button>
          {:else if p.notifications === "notDetermined"}
            <button class="btn primary" disabled={busy} on:click={allowNotes}>Allow notifications</button>
            <span class="faint">macOS asks once.</span>
          {:else}
            <span class="faint">Notifications work from the installed app.</span>
          {/if}
        </p>
        <label class="perm toggle">
          <input type="checkbox" checked={p.keepRunning} disabled={busy} on:change={(e) => keepRunning(e.currentTarget.checked)} />
          <span>
            <b>Keep running in the menu bar</b>
            <p>
              Notifications come from the app, so it has to be running. With this on, closing the window leaves
              Mohtaat in the menu bar, and it starts there, out of sight, when you log in. Quit it from the menu
              bar icon.
            </p>
          </span>
        </label>
        {#if !p.keepRunning}
          <p class="faint">Without it, notifications only arrive while Mohtaat is open.</p>
        {/if}
        {#if error}<p class="err">{error}</p>{/if}
      </div>
    {:else}
      <div class="page">
        <p class="kicker">Step 4 of 4</p>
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
        <label class="perm toggle">
          <input type="checkbox" bind:checked={scanNow} />
          <span>
            <b>Scan every check when I finish</b>
            <p>Takes a minute or two. Leave it off to start from what is already known.</p>
          </span>
        </label>
      </div>
    {/if}
  </div>

  <div class="foot">
    <button class="lnk skip" on:click={() => dispatch("finish", { scan: false })}>
      {step === 0 ? "Skip setup" : "Close"}
    </button>
    <div class="dots">
      {#each [0, 1, 2, 3, 4] as i}<button class:on={i === step} on:click={() => go(i)} aria-label="Step {i}"></button>{/each}
    </div>
    <div class="nav">
      {#if step > 0}<button class="btn" on:click={() => go(step - 1)}>Back</button>{/if}
      {#if step === LAST}
        <button class="btn primary" on:click={() => dispatch("finish", { scan: scanNow })}>Finish</button>
      {:else}
        <button class="btn primary" on:click={() => go(step + 1)}>
          <span class="swap"><span aria-hidden={stepDone}>Skip for now</span><span aria-hidden={!stepDone}>Continue</span></span>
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
  .move { width: 100%; text-align: left; margin-top: 8px; }
  .move .act { margin-top: 6px; }
  .grants { display: flex; flex-direction: column; background: var(--card); border: 1px solid var(--rule); border-radius: var(--r); }
  .grant { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 9px 14px; }
  .gname { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
  .gname b { font-size: 13px; font-weight: 600; }
  .gname b.mono { font-family: var(--mono); font-weight: 400; }
  .gname .faint { font-size: 12px; }
  .steps { margin: 2px 0 0; padding-left: 18px; display: flex; flex-direction: column; gap: 3px; font-size: 12.5px; color: var(--ink-soft); }
  .steps b { color: var(--ink); }
  .toggle { flex-direction: row; align-items: flex-start; gap: 10px; cursor: pointer; }
  .toggle input { margin: 3px 0 0; accent-color: var(--ink); flex: none; }
  .toggle span { display: flex; flex-direction: column; gap: 3px; }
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
