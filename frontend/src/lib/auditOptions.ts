import { writable } from "svelte/store";

// Which checks the next audit leaves out, remembered between launches. Stored
// as the left-out ids rather than the chosen ones, so a check added in a later
// release runs by default.
const KEY = "mohtaat:skippedChecks";

function load(): string[] {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) return JSON.parse(raw) as string[];
  } catch {
    // Storage can be unavailable or hold junk; running everything is fine.
  }
  return [];
}

export const skippedChecks = writable<string[]>(load());

skippedChecks.subscribe((value) => {
  try {
    localStorage.setItem(KEY, JSON.stringify(value));
  } catch {
    // Nothing to persist to; the choice still applies for this session.
  }
});
