// The shapes the Go side emits (internal/audit/types.go) and the few rules
// every screen agrees on: how severities rank, what counts as flagged, and
// which finding is worst. Reviewed ("ignored") findings drop out of all of it.

export type Severity = "high" | "medium" | "low" | "info";

export type Finding = {
  id: string;
  severity: Severity;
  title: string;
  detail: string;
  path?: string;
};

export type Section = {
  id: string;
  title: string;
  description: string;
  needsAdmin: boolean;
  findings: Finding[] | null;
  raw: string;
  skipped?: string;
  partial: boolean;
  error?: string;
  durationMs: number;
};

export type SectionInfo = { id: string; title: string; description: string; needsAdmin: boolean };

export const RANK: Record<Severity, number> = { high: 3, medium: 2, low: 1, info: 0 };

export const visible = (r: Section | undefined, ignored: Set<string>): Finding[] =>
  (r?.findings ?? []).filter((f) => !ignored.has(f.id));

// Anything above informational: what the counts, the sidebar and the
// overview treat as something to look at.
export const flagged = (r: Section | undefined, ignored: Set<string>): Finding[] =>
  visible(r, ignored).filter((f) => f.severity !== "info");

export const worst = (r: Section | undefined, ignored: Set<string>): Severity =>
  visible(r, ignored).reduce<Severity>((w, f) => (RANK[f.severity] > RANK[w] ? f.severity : w), "info");

export const bySeverity = (a: Finding, b: Finding) => RANK[b.severity] - RANK[a.severity];

// Where one check stands (checks.go): its latest result, when it ran, and
// the flagged IDs of the run before. previous is null after a first run, so
// nothing in it is marked new.
export type CheckState = {
  section: Section;
  scannedAt: string;
  admin: boolean;
  previous: string[] | null;
};

// The admin helper's registration, as helper_darwin.go reports it.
export type HelperStatus = "notRegistered" | "requiresApproval" | "enabled" | "unavailable";

// A check's state older than this is shown as stale.
export const STALE_MS = 24 * 60 * 60 * 1000;

export const isStale = (st: CheckState | undefined, now = Date.now()) =>
  !!st && now - new Date(st.scannedAt).getTime() > STALE_MS;

// What the check list and the overview say about one check.
export type Status =
  | { kind: "review"; sev: "high" | "medium" | "low"; n: number }
  | { kind: "clean" }
  | { kind: "needsAdmin" }
  | { kind: "notScanned" };

export function statusOf(st: CheckState | undefined, ignored: Set<string>): Status {
  if (!st) return { kind: "notScanned" };
  if (st.section.skipped) return { kind: "needsAdmin" };
  const n = flagged(st.section, ignored).length;
  if (n) return { kind: "review", sev: worst(st.section, ignored) as "high" | "medium" | "low", n };
  return { kind: "clean" };
}

export function relTime(iso: string, now = Date.now()): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return "";
  const minutes = Math.floor((now - then) / 60000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days}d ago`;
  return new Date(iso).toLocaleDateString();
}

// Notification permission, as notify_darwin.go reports it.
export type NotesStatus = "notDetermined" | "denied" | "authorized" | "provisional" | "unavailable";

// Where the running app is (install.go).
export type Location = { path: string; ok: boolean; diskImage: boolean; translocated: boolean };

// Why an approved helper is not answering (perms.go): not running (not
// started yet, or stopped), the account is not an administrator, or it
// refused this copy of Mohtaat. Empty while it answers.
export type HelperProblem = "" | "notRunning" | "notAdmin" | "refused" | "outdated";

// What the setup guide polls (app.go). helperFullDiskAccess is null while
// the helper does not answer. loginItem is the agent that starts Mohtaat at
// login, with the same states as the helper.
export type Permissions = {
  helper: HelperStatus;
  helperRunning: boolean;
  helperProblem: HelperProblem;
  helperError: string;
  fullDiskAccess: boolean;
  helperFullDiskAccess: boolean | null;
  notifications: NotesStatus;
  keepRunning: boolean;
  loginItem: HelperStatus;
  location: Location;
};

// One thing the process watcher saw (internal/helper Live).
export type LiveEvent = {
  seq: number;
  at: string;
  kind: "start" | "exit" | "connect";
  pid: number;
  ppid?: number;
  parent?: string;
  user: string;
  path: string;
  args?: string;
  signer?: string;
  remote?: string;
  listen?: boolean;
  severity: Severity;
  reasons?: string[] | null;
};

// Flagged live activity: a start or connection worth a look. Exits only
// repeat what their start said.
export const liveFlagged = (e: LiveEvent) => e.kind !== "exit" && (e.severity === "high" || e.severity === "medium");

// How often the helper looks at processes and at connections, in seconds
// (internal/monitor/live.go; a Go test checks they match). The Live page's
// wording follows these.
export const LIVE_EVERY_SECONDS = 1;
export const LIVE_CONN_SECONDS = 10;
export const everySeconds = (n: number) => (n === 1 ? "every second" : `every ${n} seconds`);
