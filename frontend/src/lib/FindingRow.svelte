<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import type { Finding } from "./audit";

  export let finding: Finding;
  // Not seen in the previous audit: the thing that changed.
  export let fresh = false;
  export let reviewed = false;

  const dispatch = createEventDispatcher<{ reveal: string; review: { id: string; on: boolean } }>();

  // Detail lines from the checks: "! warning", "~ hint", "Label: value",
  // "Heading:" followed by "- item" chips, and anything else as plain output.
  type Line =
    | { kind: "warn" | "hint" | "plain" | "heading"; text: string }
    | { kind: "kv"; k: string; v: string }
    | { kind: "chips"; items: string[] }
    | { kind: "kvchips"; k: string; items: string[] };

  function parse(detail: string): Line[] {
    const out: Line[] = [];
    let chips: string[] = [];
    const flush = () => {
      if (chips.length) {
        // "Listening on:" plus its chips reads as one labelled row, not two.
        const prev = out[out.length - 1];
        if (prev?.kind === "heading") out[out.length - 1] = { kind: "kvchips", k: prev.text, items: chips };
        else out.push({ kind: "chips", items: chips });
      }
      chips = [];
    };
    for (const raw of (detail || "").split("\n")) {
      const l = raw.trimEnd();
      if (!l) continue;
      if (l.startsWith("- ")) { chips.push(l.slice(2)); continue; }
      flush();
      if (l.startsWith("! ")) out.push({ kind: "warn", text: l.slice(2) });
      else if (l.startsWith("~ ")) out.push({ kind: "hint", text: l.slice(2) });
      else if (/^[^:]{1,22}:$/.test(l)) out.push({ kind: "heading", text: l.slice(0, -1) });
      else {
        const m = l.match(/^([A-Za-z][A-Za-z ]{0,21}): (.+)$/);
        out.push(m ? { kind: "kv", k: m[1], v: m[2] } : { kind: "plain", text: l });
      }
    }
    flush();
    return out;
  }

  $: lines = parse(finding.detail);

  // Process findings are titled "name (pid 123, user)"; pull that apart so
  // the name reads as a process and the pid and owner as its details.
  $: proc = finding.title.match(/^(.+?) \(pid (\d+), ([^)]*)\)$/);
</script>

<li class="finding" class:reviewed>
  <div class="row">
    <span class="tag {finding.severity}">{finding.severity}</span>
    {#if proc}
      <span class="kind" title="Process name">process</span>
      <span class="proc">{proc[1]}</span>
      <span class="pid">pid {proc[2]} · {proc[3]}</span>
    {:else}
      <span class="title">{finding.title}</span>
    {/if}
    {#if fresh}<span class="new" title="Not in the previous audit">new</span>{/if}
    <span class="grow"></span>
    <span class="acts">
      {#if finding.path}
        <button class="act" on:click={() => finding.path && dispatch("reveal", finding.path)}>Show in Finder</button>
      {/if}
      {#if finding.severity !== "info" || reviewed}
        <button class="act" on:click={() => dispatch("review", { id: finding.id, on: !reviewed })}>
          {reviewed ? "Stop ignoring" : "Mark as reviewed"}
        </button>
      {/if}
    </span>
  </div>
  {#if lines.length}
    <div class="detail">
      {#each lines as l}
        {#if l.kind === "warn"}
          <div class="warn {finding.severity}">{l.text}</div>
        {:else if l.kind === "hint"}
          <div class="hint">{l.text}</div>
        {:else if l.kind === "heading"}
          <div class="kv"><span class="k">{l.text}</span></div>
        {:else if l.kind === "kv"}
          <div class="kv"><span class="k">{l.k}</span><span class="v">{l.v}</span></div>
        {:else if l.kind === "kvchips"}
          <div class="kv"><span class="k">{l.k}</span><div class="chips">{#each l.items as c}<code>{c}</code>{/each}</div></div>
        {:else if l.kind === "chips"}
          <div class="chips">{#each l.items as c}<code>{c}</code>{/each}</div>
        {:else}
          <div class="plain">{l.text}</div>
        {/if}
      {/each}
    </div>
  {/if}
</li>

<style>
  .finding { padding: 6px 12px 7px; border-top: 1px solid var(--rule); user-select: text; }
  .finding:first-child { border-top: none; }
  .finding.reviewed { opacity: 0.5; }

  .row { display: flex; align-items: center; gap: 10px; min-width: 0; }
  .title { font-size: 13.5px; font-weight: 500; min-width: 0; word-break: break-word; }
  .grow { flex: 1; }

  /* A process name: monospace on a wash, with a small label, so it reads as
     a thing running on the Mac rather than a sentence. */
  .kind {
    flex: none; font-family: var(--mono); font-size: 9.5px; text-transform: uppercase;
    letter-spacing: 0.06em; color: var(--ink-faint);
  }
  .proc {
    font-family: var(--mono); font-size: 12.5px; font-weight: 700; min-width: 0; word-break: break-word;
    padding: 1px 7px; border-radius: 4px; background: var(--card-sunken); color: var(--ink);
  }
  .pid { flex: none; font-family: var(--mono); font-size: 11px; color: var(--ink-faint); white-space: nowrap; }

  .tag {
    flex: none; min-width: 44px; font-family: var(--mono); font-size: 10px; text-transform: uppercase;
    letter-spacing: 0.03em; padding: 2px 6px; border-radius: 4px;
    white-space: nowrap; text-align: center;
  }
  .tag.high { color: var(--danger); background: var(--danger-bg); }
  .tag.medium { color: var(--copy); background: var(--copy-bg); }
  .tag.low { color: var(--link); background: var(--link-bg); }
  .tag.info { color: var(--ink-faint); background: var(--card-sunken); }

  /* Not a severity, so no hue: an ink outline. */
  .new {
    flex: none; font-family: var(--mono); font-size: 9.5px; font-weight: 700; text-transform: uppercase;
    letter-spacing: 0.06em; padding: 1px 5px; border-radius: 4px; border: 1px solid var(--ink); color: var(--ink);
  }

  .acts { flex: none; display: flex; gap: 14px; user-select: none; }
  .act { font-size: 12px; color: var(--ink-soft); white-space: nowrap; }
  .act:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 2px; }

  /* Indented to the title, past the severity tag. */
  .detail { margin: 3px 0 0 54px; display: flex; flex-direction: column; gap: 2px; font-size: 12.5px; }
  .kv { display: grid; grid-template-columns: 96px 1fr; gap: 10px; align-items: baseline; }
  .k { color: var(--ink-faint); font-size: 12px; }
  .v { font-family: var(--mono); font-size: 11.5px; color: var(--ink); word-break: break-all; }
  .warn { font-weight: 600; color: var(--copy); }
  .warn.high { color: var(--danger); }
  .warn.low, .warn.info { color: var(--ink); }
  .hint { color: var(--ink-soft); font-size: 12px; line-height: 1.45; }
  .plain { color: var(--ink-soft); font-family: var(--mono); font-size: 11.5px; word-break: break-all; }
  .chips { display: flex; flex-wrap: wrap; gap: 5px; margin: 0; }
  .chips code {
    font-family: var(--mono); font-size: 11px; padding: 0 6px; border-radius: 4px;
    color: var(--ink-soft); background: var(--card-sunken); word-break: break-all;
  }

  @media (max-width: 760px) {
    .detail { margin-left: 0; }
  }
</style>
