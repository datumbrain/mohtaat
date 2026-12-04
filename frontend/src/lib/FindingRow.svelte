<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import type { Finding } from "./audit";

  export let finding: Finding;
  // Not flagged the last time this check ran: the thing that changed.
  export let fresh = false;
  export let reviewed = false;

  const dispatch = createEventDispatcher<{ reveal: string; review: { id: string; on: boolean } }>();

  // Detail lines from the checks: "! warning", "~ hint", "Label: value",
  // "Heading:" followed by "- item" chips, and anything else as plain output.
  type Line =
    | { kind: "warn" | "hint" | "plain"; text: string }
    | { kind: "kv"; k: string; v: string }
    | { kind: "list"; k: string; items: string[] };

  function parse(detail: string): Line[] {
    const out: Line[] = [];
    let heading = "";
    // A heading that came from a "Label: value" line already printed as a
    // value; on its own, with no items after it, it must not print again.
    let fromValue = false;
    let items: string[] = [];
    const flush = () => {
      if (items.length) out.push({ kind: "list", k: heading, items });
      else if (heading && !fromValue) out.push({ kind: "plain", text: heading });
      heading = "";
      fromValue = false;
      items = [];
    };
    for (const raw of (detail || "").split("\n")) {
      const l = raw.trimEnd();
      if (!l) continue;
      if (l.startsWith("- ")) { items.push(l.slice(2)); continue; }
      // "Connections: 2 total" is a value, and the "- a->b" items after it
      // belong to it, so it is a heading too.
      const kv = l.match(/^([A-Za-z][A-Za-z ]{0,21}): (.+)$/);
      flush();
      if (l.startsWith("! ")) out.push({ kind: "warn", text: l.slice(2) });
      else if (l.startsWith("~ ")) out.push({ kind: "hint", text: l.slice(2) });
      else if (/^[^:]{1,22}:$/.test(l)) heading = l.slice(0, -1);
      else if (kv) { out.push({ kind: "kv", k: kv[1], v: kv[2] }); heading = kv[1]; fromValue = true; }
      else out.push({ kind: "plain", text: l });
    }
    flush();
    // A "Label: value" followed by its own list reads as one entry.
    return out.filter((l, i) => !(l.kind === "kv" && out[i + 1]?.kind === "list" && (out[i + 1] as { k: string }).k === l.k));
  }

  $: lines = parse(finding.detail);
  $: warns = lines.filter((l) => l.kind === "warn").map((l) => (l as { text: string }).text);
  $: hints = lines.filter((l) => l.kind === "hint").map((l) => (l as { text: string }).text);
  $: facts = lines.filter((l) => l.kind === "kv" || l.kind === "list" || l.kind === "plain");

  // Process findings are titled "name (pid 123, user)"; the name is what a
  // person recognises, the pid and owner are fine print.
  $: proc = finding.title.match(/^(.+?) \(pid (\d+)(?:, ([^)]*))?\)$/);
  $: name = proc ? proc[1] : finding.title;

  const plural = (n: number, one: string, many = one + "s") => `${n} ${n === 1 ? one : many}`;

  // One quiet line of the facts that matter most, in words, so the row reads
  // without opening it.
  $: summary = (() => {
    const bits: string[] = [];
    const ports = lines.find((l) => l.kind === "list" && l.k === "Listening on") as { items: string[] } | undefined;
    if (ports) bits.push(`listening on ${plural(ports.items.length, "port")}`);
    const conns = finding.detail?.match(/Connections: (\d+) total, (\d+) to the internet/);
    if (conns) bits.push(`${plural(+conns[1], "connection")}, ${+conns[2] ? `${conns[2]} to the internet` : "none to the internet"}`);
    if (!bits.length) {
      // Otherwise the first value says what this is: a shell line, a command,
      // a profile name.
      const kv = lines.find((l) => l.kind === "kv" && !/^(Path|Executable|Program)$/.test(l.k)) as { k: string; v: string } | undefined;
      if (kv) bits.push(kv.v);
    }
    if (proc) bits.push(proc[3] ? `pid ${proc[2]}, ${proc[3]}` : `pid ${proc[2]}`);
    return bits.join(" · ");
  })();

  const sevLabel: Record<string, string> = { high: "High", medium: "Medium", low: "Low", info: "Info" };

  let open = false;
</script>

<li class="finding" class:reviewed class:open>
  <!-- svelte-ignore a11y-click-events-have-key-events a11y-no-static-element-interactions -->
  <div class="main" on:click={() => (open = !open)}>
    <span class="dot {finding.severity}" aria-hidden="true"></span>
    <div class="body">
      <div class="top">
        <span class="name">{name}</span>
        {#if fresh}<span class="new" title="Not flagged the last time this check ran">New</span>{/if}
        {#if reviewed}<span class="seen">Reviewed</span>{/if}
      </div>
      {#if warns.length}
        <p class="why {finding.severity}">{warns.join(". ")}.</p>
      {:else if hints.length}
        <p class="why soft">{hints[0]}</p>
      {/if}
      {#if summary}<p class="summary">{summary}</p>{/if}
    </div>
    <div class="side">
      <span class="sev {finding.severity}">{sevLabel[finding.severity] ?? finding.severity}</span>
      <svg class="chev" class:up={open} viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
        <path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </div>
  </div>

  {#if open}
    <div class="more">
      {#if facts.length}
        <dl class="facts">
          {#each facts as l}
            {#if l.kind === "kv"}
              <dt>{l.k}</dt><dd><code>{l.v}</code></dd>
            {:else if l.kind === "list"}
              <dt>{l.k || "Items"}</dt>
              <dd class="items">{#each l.items as it}<code>{it}</code>{/each}</dd>
            {:else if l.kind === "plain"}
              <dt></dt><dd><code>{l.text}</code></dd>
            {/if}
          {/each}
        </dl>
      {/if}
      {#each warns.length ? hints : hints.slice(1) as h}<p class="hint">{h}</p>{/each}
      <div class="acts">
        {#if finding.severity !== "info" || reviewed}
          <button class="btn" on:click={() => dispatch("review", { id: finding.id, on: !reviewed })}>
            <span class="swap"><span aria-hidden={!(reviewed)}>Stop ignoring</span><span aria-hidden={reviewed}>I know this one</span></span>
          </button>
        {/if}
        {#if finding.path}
          <button class="btn quiet" on:click={() => finding.path && dispatch("reveal", finding.path)}>Show in Finder</button>
        {/if}
      </div>
    </div>
  {/if}
</li>

<style>
  .finding { border-top: 1px solid var(--rule); user-select: text; }
  .finding:first-child { border-top: none; }
  .finding.reviewed .main { opacity: 0.55; }

  .main {
    display: flex; align-items: flex-start; gap: 12px; padding: 12px 16px;
    cursor: pointer; user-select: none; transition: background 0.12s;
  }
  .main:hover { background: color-mix(in srgb, var(--card-sunken) 55%, transparent); }
  .finding.open .main { background: color-mix(in srgb, var(--card-sunken) 55%, transparent); }

  /* Severity is a dot and a word, not a coloured box. */
  .dot { flex: none; width: 9px; height: 9px; border-radius: 50%; margin-top: 6px; background: var(--rule-strong); }
  .dot.high { background: var(--danger); box-shadow: 0 0 0 3px var(--danger-bg); }
  .dot.medium { background: var(--copy); box-shadow: 0 0 0 3px var(--copy-bg); }
  .dot.low { background: var(--link); }

  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .top { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .name { font-size: 14.5px; font-weight: 600; color: var(--ink); min-width: 0; word-break: break-word; }

  .why { margin: 0; font-size: 13.5px; line-height: 1.45; color: var(--ink); }
  .why.high { color: var(--danger); }
  .why.medium { color: var(--copy); }
  .why.soft { color: var(--ink-soft); }
  .summary {
    margin: 1px 0 0; font-size: 12.5px; color: var(--ink-faint);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }

  .new {
    flex: none; font-size: 11px; font-weight: 600; padding: 1px 7px; border-radius: 99px;
    color: var(--paper); background: var(--ink);
  }
  .seen { flex: none; font-size: 11px; color: var(--ink-faint); }

  .side { flex: none; display: flex; align-items: center; gap: 8px; padding-top: 2px; }
  .sev { font-size: 12px; font-weight: 500; color: var(--ink-faint); }
  .sev.high { color: var(--danger); }
  .sev.medium { color: var(--copy); }
  .chev { color: var(--ink-faint); transition: transform 0.15s; }
  .chev.up { transform: rotate(180deg); }

  .more {
    padding: 2px 16px 14px 37px; display: flex; flex-direction: column; gap: 10px;
    background: color-mix(in srgb, var(--card-sunken) 55%, transparent);
    animation: rise 0.18s ease both;
  }
  .facts { margin: 0; display: grid; grid-template-columns: 110px 1fr; gap: 6px 14px; align-items: baseline; }
  dt { font-size: 12px; color: var(--ink-faint); }
  dd { margin: 0; min-width: 0; }
  dd code {
    font-family: var(--mono); font-size: 11.5px; color: var(--ink); word-break: break-all;
  }
  .items { display: flex; flex-wrap: wrap; gap: 5px; }
  .items code { padding: 1px 7px; border-radius: 5px; background: var(--card); border: 1px solid var(--rule); color: var(--ink-soft); }
  .hint { margin: 0; font-size: 12.5px; line-height: 1.5; color: var(--ink-soft); max-width: 70ch; }

  .acts { display: flex; gap: 8px; user-select: none; }
  .btn {
    padding: 4px 12px; border-radius: 6px; font-size: 12.5px; font-weight: 500;
    background: var(--ink); color: var(--paper);
  }
  .btn:hover { opacity: 0.88; }
  .btn.quiet { background: transparent; color: var(--ink-soft); border: 1px solid var(--rule-strong); }
  .btn.quiet:hover { color: var(--ink); border-color: var(--ink-faint); opacity: 1; }

  @media (max-width: 760px) {
    .more { padding-left: 16px; }
    .facts { grid-template-columns: 1fr; gap: 2px; }
  }
</style>
