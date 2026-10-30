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
    RestartHelper,
    RevealApp,
    RevealHelper,
    SetKeepRunning,
  } from "../../wailsjs/go/main/App";
  import Monogram from "./Monogram.svelte";
  import NotifySettings from "./NotifySettings.svelte";
  import type { Permissions as Perms } from "./audit";
  import { LAST_STEP, STEP, fdaFor, fdaStep, helperStep, loginView, notesStep, problemText, stepView } from "./setup";

  // Opened at a step: 0 intro, 1 admin helper, 2 Full Disk Access,
  // 3 notifications, 4 first scan. Every permission step can be skipped.
  // What each step shows and offers is worked out in setup.ts.
  export let step = 0;

  // finish fires once, however the guide is left; scan says whether to scan
  // every check now. perms keeps the app's own view of the permissions in step
  // with what the guide sees.
  const dispatch = createEventDispatcher<{ finish: { scan: boolean }; perms: Perms }>();

  let p: Perms = {
    helper: "unavailable",
    helperRunning: false,
    helperProblem: "",
    helperError: "",
    fullDiskAccess: false,
    helperFullDiskAccess: null,
    notifications: "unavailable",
    keepRunning: false,
    loginItem: "unavailable",
    location: { path: "", ok: true, diskImage: false, translocated: false },
  };
  // Nothing is offered until the first answer, so the placeholder above never
  // shows as "not available".
  let loaded = false;
  let busy = false;
  let error = "";
  let scanNow = true;
  // A restarted helper is gone for a few seconds; until then that is not a
  // problem worth showing.
  let restartingUntil = 0;
  let now = Date.now();

  // One question at a time: asking the helper can take a moment, and polls
  // must not pile up behind a slow one.
  let polling = false;
  async function poll() {
    if (polling) return;
    polling = true;
    try {
      p = (await Permissions()) as Perms;
      loaded = true;
      now = Date.now();
      dispatch("perms", p);
    } catch {
      // Keep the last answer; the next poll tries again.
    } finally {
      polling = false;
    }
  }

  // Granting happens in System Settings, outside the app, so the guide looks
  // again every two seconds and each step turns green on its own.
  let timer: ReturnType<typeof setInterval> | undefined;
  $: watching = step < LAST_STEP;
  $: {
    clearInterval(timer);
    timer = watching ? setInterval(poll, 2000) : undefined;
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

  function go(to: number) {
    error = "";
    step = to;
  }

  // Opens the Full Disk Access list and, beside it, a Finder window on the
  // program to drag into it.
  const openFda = () =>
    attempt(async () => {
      await OpenFullDiskAccess();
      await (fdaFor(p) === "helper" ? RevealHelper() : RevealApp());
    });
  const restartHelper = () =>
    attempt(async () => {
      await RestartHelper();
      restartingUntil = Date.now() + 20_000;
    });

  $: restarting = now < restartingUntil && !p.helperRunning;
  $: welcome = stepView(STEP.welcome, p);
  $: helperV = helperStep(p);
  $: fdaV = fdaStep(p);
  $: notesV = notesStep(p);
  $: login = loginView(p);
  $: stepDone = loaded && stepView(step, p).done;
</script>

<div class="setup">
  <div class="drag" style="--wails-draggable:drag"></div>
  <div class="body">
    {#if step === STEP.welcome}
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
        {#if loaded && welcome.actions.includes("move")}
          <div class="perm move" data-testid="move">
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
              <button class="btn primary" disabled={busy} on:click={() => attempt(() => MoveToApplications())}>Move to Applications</button>
              <span class="faint">Mohtaat reopens from there.</span>
            </p>
          </div>
        {/if}
        {#if error}<p class="err" role="alert">{error}</p>{/if}
        <p class="hint">Three optional permissions follow. Each can be skipped and set up later from the sidebar.</p>
      </div>
    {:else if step === STEP.helper}
      <div class="page">
        <p class="kicker">Step 1 of 4</p>
        <h2>Admin helper {#if loaded}<span class="st {helperV.tone}" data-testid="status">{helperV.status}</span>{/if}</h2>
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
        {#if loaded}
          {#if helperV.done}
            <p class="act">
              <span class="ok">Installed, approved and running.</span>
              <button class="lnk" disabled={busy} on:click={() => attempt(() => RemoveHelper())}>Remove helper</button>
            </p>
          {:else if p.helper === "enabled"}
            <div class="problem" role="status">
              <p>{problemText[p.helperProblem || "notRunning"]}</p>
              {#if p.helperError}<p class="detail">{p.helperError}</p>{/if}
              <p class="act">
                <button class="btn" disabled={busy} on:click={() => attempt(() => RemoveHelper())}>Remove helper</button>
                <button class="lnk" on:click={() => OpenLoginItems()}>Open Login Items</button>
              </p>
            </div>
          {:else if helperV.actions.includes("toWelcome")}
            <p class="act faint">
              Move Mohtaat to Applications first; the helper runs from there.
              <button class="lnk" on:click={() => go(STEP.welcome)}>Back to the start</button>
            </p>
          {:else if helperV.actions.includes("approve")}
            <p class="act">
              <span>Turn on <b>Mohtaat</b> under <i>Allow in the Background</i> in Login Items. This step turns green on its own.</span>
              <button class="lnk" on:click={() => OpenLoginItems()}>Open Login Items</button>
            </p>
          {:else if helperV.actions.includes("install")}
            <p class="act">
              <button class="btn primary" disabled={busy} on:click={() => attempt(() => InstallHelper())}><span class="swap"><span aria-hidden={!busy}>Installing…</span><span aria-hidden={busy}>Install helper</span></span></button>
              <span class="faint">Opens System Settings to approve it.</span>
            </p>
          {:else}
            <p class="act faint">{helperV.blocked}</p>
          {/if}
        {/if}
        {#if error}<p class="err" role="alert">{error}</p>{/if}
      </div>
    {:else if step === STEP.fda}
      <div class="page">
        <p class="kicker">Step 2 of 4</p>
        <h2>Full Disk Access {#if loaded}<span class="st {restarting ? 'off' : fdaV.tone}" data-testid="status">{restarting ? "Restarting the helper…" : fdaV.status}</span>{/if}</h2>
        <p class="lead">
          Lets Mohtaat read the privacy database, to list which apps can record your screen, watch your
          keyboard or control other apps.
          {#if fdaFor(p) === "helper"}
            The admin helper reads it, so the helper is what needs access; the app itself does not.
          {:else}
            Without the admin helper, the app reads it itself, so the app needs access. Once the helper is on,
            the helper needs it instead.
          {/if}
        </p>
        {#if loaded}
          <div class="grants">
            <div class="grant">
              {#if fdaFor(p) === "helper"}
                <span class="gname"><b class="mono">mohtaatd</b><span class="faint">The admin helper, inside Mohtaat.app</span></span>
              {:else}
                <span class="gname"><b>Mohtaat</b><span class="faint">The app</span></span>
              {/if}
              <span class="st {fdaV.done ? 'on' : 'off'}">{fdaV.done ? "Granted" : fdaV.actions.includes("toHelper") ? "Unknown" : "Not granted"}</span>
            </div>
          </div>
          {#if restarting}
            <p class="act faint">The helper is starting again. This step turns green once it has access.</p>
          {:else if fdaV.actions.includes("toHelper")}
            <div class="problem" role="status">
              <p>The helper isn't answering, so it can't say whether it has access. Sort that out on the helper step first.</p>
              <p class="act"><button class="btn" on:click={() => go(STEP.helper)}>Go to the helper step</button></p>
            </div>
          {:else if fdaV.done}
            <p class="act"><span class="ok">Granted.</span></p>
          {:else}
            <div class="perm">
              <b>How</b>
              <ol class="steps">
                <li>Press <b>Open settings</b>. System Settings opens on Full Disk Access, with a Finder window beside it.</li>
                {#if fdaFor(p) === "helper"}
                  <li>
                    Drag <code>mohtaatd</code> from Finder into the list. macOS only lists programs that were added
                    to it. Make sure its switch is on.
                  </li>
                {:else}
                  <li>
                    Drag <b>Mohtaat</b> from Finder into the list, or press <b>+</b> and pick it in Applications.
                    macOS only lists apps that were added to it. Make sure its switch is on.
                  </li>
                  <li>If macOS offers to quit and reopen Mohtaat, <b>Later</b> is fine.</li>
                {/if}
              </ol>
            </div>
            <p class="act">
              <button class="btn primary" disabled={busy} on:click={openFda}>Open settings</button>
              <span class="faint">This step turns green on its own once granted.</span>
            </p>
            {#if fdaV.actions.includes("restartHelper")}
              <p class="act faint">
                Already switched on? macOS applies it when the helper starts.
                <button class="lnk" disabled={busy} on:click={restartHelper}>Restart the helper</button>
              </p>
            {/if}
          {/if}
        {/if}
        {#if error}<p class="err" role="alert">{error}</p>{/if}
      </div>
    {:else if step === STEP.notes}
      <div class="page">
        <p class="kicker">Step 3 of 4</p>
        <h2>Notifications {#if loaded}<span class="st {notesV.tone}" data-testid="status">{notesV.status}</span>{/if}</h2>
        <p class="lead">
          Mohtaat tells you when something new turns up: a finding from the background checks, or a
          suspicious program starting. By default only high-risk ones, so it stays worth reading.
        </p>
        {#if loaded}
          <p class="act">
            {#if p.notifications === "authorized" || p.notifications === "provisional"}
              <span class="ok">Allowed.</span>
            {:else if notesV.actions.includes("openNoteSettings")}
              <span>Notifications are turned off for Mohtaat, and macOS won't ask again.</span>
              <button class="lnk" on:click={() => attempt(() => OpenNotificationSettings())}>Turn them on in System Settings</button>
            {:else if notesV.actions.includes("allowNotes")}
              <button class="btn primary" disabled={busy} on:click={() => attempt(() => RequestNotifications())}>Allow notifications</button>
              <span class="faint">macOS asks once.</span>
            {:else}
              <span class="faint">{notesV.blocked}</span>
            {/if}
          </p>
          <label class="perm toggle">
            <input type="checkbox" checked={p.keepRunning} disabled={busy} on:change={(e) => attempt(() => SetKeepRunning(e.currentTarget.checked))} />
            <span>
              <b>Keep running in the menu bar</b>
              <p>
                Notifications come from the app, so it has to be running. With this on, closing the window leaves
                Mohtaat in the menu bar, and it starts there, out of sight, when you log in. Quit it from the menu
                bar icon.
              </p>
            </span>
          </label>
          {#if login}
            <p class="act" data-testid="login">
              <span class:ok={login.done} class:warn={login.tone === "warn"} class:faint={login.tone === "off"}>{login.status}.</span>
              {#if login.actions.includes("openLoginItems")}
                <span>Turn <b>Mohtaat</b> back on in Login Items to start it at login.</span>
                <button class="lnk" on:click={() => OpenLoginItems()}>Open Login Items</button>
              {:else if login.actions.includes("retryLogin")}
                <button class="lnk" disabled={busy} on:click={() => attempt(() => SetKeepRunning(true))}>Try again</button>
              {:else if login.blocked}
                <span class="faint">{login.blocked}</span>
              {/if}
            </p>
          {:else}
            <p class="faint">Without it, notifications only arrive while Mohtaat is open.</p>
          {/if}
          <NotifySettings />
        {/if}
        {#if error}<p class="err" role="alert">{error}</p>{/if}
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
              <li>Ask <i>"do I recognise this?"</i> If yes, press <b>I know this one</b>.</li>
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
      {step === STEP.welcome ? "Skip setup" : "Close"}
    </button>
    <div class="dots">
      {#each [0, 1, 2, 3, 4] as i}<button class:on={i === step} on:click={() => go(i)} aria-label="Step {i}"></button>{/each}
    </div>
    <div class="nav">
      {#if step > 0}<button class="btn" on:click={() => go(step - 1)}>Back</button>{/if}
      {#if step === LAST_STEP}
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
  .st.warn { color: var(--copy); background: var(--copy-bg); }
  .warn { color: var(--copy); font-weight: 600; }
  /* A quiet wash, no coloured edge: something is in the way, and what to do. */
  .problem {
    display: flex; flex-direction: column; gap: 6px; padding: 11px 14px; border-radius: var(--r);
    background: var(--card-sunken); font-size: 12.5px; color: var(--ink-soft);
  }
  .problem p { margin: 0; }
  .problem .detail { font-family: var(--mono); font-size: 11px; color: var(--ink-faint); word-break: break-word; user-select: text; }
  .problem .act { margin: 2px 0 0; }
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
  .lnk:disabled { opacity: 0.5; cursor: default; }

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
