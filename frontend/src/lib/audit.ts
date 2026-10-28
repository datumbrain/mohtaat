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

// One past audit, as history.go summarizes it for the sidebar.
export type AuditRecord = {
  id: string;
  startedAt: string;
  admin: boolean;
  checks: number;
  high: number;
  medium: number;
  low: number;
  info: number;
  skipped: number;
};

// A finished audit's full report. previous is null for the first audit ever,
// so nothing in it is marked new.
export type AuditResult = {
  id: string;
  startedAt: string;
  admin: boolean;
  sections: Section[];
  previous: string[] | null;
};
