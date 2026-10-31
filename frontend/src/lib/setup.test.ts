import { describe, expect, it } from "vitest";
import type { HelperProblem, HelperStatus, NotesStatus, Permissions } from "./audit";
import {
  STEP,
  fdaDone,
  fdaFor,
  fdaStep,
  helperStep,
  loginView,
  notesStep,
  stepView,
  type Action,
  type StepView,
} from "./setup";

const base: Permissions = {
  helper: "notRegistered",
  helperRunning: false,
  helperProblem: "",
  helperError: "",
  fullDiskAccess: false,
  helperFullDiskAccess: null,
  notifications: "notDetermined",
  keepRunning: false,
  loginItem: "notRegistered",
  location: { path: "/Applications/Mohtaat.app", ok: true, diskImage: false, translocated: false },
};
const perms = (over: Partial<Permissions> = {}): Permissions => ({ ...base, ...over });
const running = { helper: "enabled" as const, helperRunning: true, helperFullDiskAccess: false };
const offDmg = { location: { path: "/Volumes/Mohtaat/Mohtaat.app", ok: false, diskImage: true, translocated: false } };

describe("helper step", () => {
  it("offers install, then approval, then shows it on", () => {
    expect(helperStep(perms()).actions).toEqual(["install"]);
    expect(helperStep(perms({ helper: "requiresApproval" })).actions).toEqual(["approve"]);
    const on = helperStep(perms(running));
    expect(on.done).toBe(true);
    expect(on.status).toBe("On");
  });

  it("is not done while an approved helper does not answer", () => {
    for (const problem of ["notRunning", "notAdmin", "refused"] as HelperProblem[]) {
      const v = helperStep(perms({ helper: "enabled", helperProblem: problem }));
      expect(v.done).toBe(false);
      expect(v.tone).toBe("warn");
      // Removing it is always possible, and installing again fixes a stale
      // registration.
      expect(v.actions).toContain("remove");
    }
    expect(helperStep(perms({ helper: "enabled", helperProblem: "notAdmin" })).status).toBe("Admins only");
  });

  it("is not done while the helper answering is an older build", () => {
    const v = helperStep(perms({ ...running, helperProblem: "outdated" }));
    expect(v.done).toBe(false);
    expect(v.status).toBe("Out of date");
    expect(v.actions).toContain("remove");
  });

  it("sends a copy outside Applications back to be moved first", () => {
    expect(helperStep(perms({ ...offDmg })).actions).toEqual(["toWelcome"]);
    expect(helperStep(perms({ ...offDmg, helper: "requiresApproval" })).actions).toEqual(["toWelcome"]);
  });

  it("explains itself where there is no helper to install", () => {
    const v = helperStep(perms({ helper: "unavailable" }));
    expect(v.actions).toEqual([]);
    expect(v.blocked).toMatch(/installed app/);
  });
});

describe("Full Disk Access step", () => {
  it("asks for the helper while it is on, and only for the helper", () => {
    // The app's own access does not matter then.
    expect(fdaFor(perms(running))).toBe("helper");
    expect(fdaDone(perms({ ...running, fullDiskAccess: true, helperFullDiskAccess: false }))).toBe(false);
    expect(fdaDone(perms({ ...running, fullDiskAccess: false, helperFullDiskAccess: true }))).toBe(true);
  });

  it("asks for the app without the helper", () => {
    for (const helper of ["notRegistered", "requiresApproval", "unavailable"] as HelperStatus[]) {
      expect(fdaFor(perms({ helper }))).toBe("app");
      expect(fdaDone(perms({ helper, fullDiskAccess: true }))).toBe(true);
      expect(fdaStep(perms({ helper })).actions).toEqual(["openFda"]);
    }
  });

  it("offers a restart for a grant made while the helper ran", () => {
    expect(fdaStep(perms(running)).actions).toEqual(["openFda", "restartHelper"]);
  });

  it("does not wait forever on a helper that does not answer", () => {
    const v = fdaStep(perms({ helper: "enabled", helperProblem: "notRunning" }));
    expect(v.done).toBe(false);
    expect(v.actions).toEqual(["toHelper"]);
  });
});

describe("notifications step", () => {
  it("counts either choice as done", () => {
    expect(notesStep(perms({ notifications: "authorized" })).done).toBe(true);
    expect(notesStep(perms({ notifications: "provisional" })).done).toBe(true);
    // The case from the field: notifications refused, menu bar ticked.
    expect(notesStep(perms({ notifications: "denied", keepRunning: true })).done).toBe(true);
    expect(notesStep(perms({ notifications: "denied", keepRunning: false })).done).toBe(false);
  });

  it("offers the prompt once and System Settings after a refusal", () => {
    expect(notesStep(perms()).actions).toEqual(["allowNotes"]);
    expect(notesStep(perms({ notifications: "denied" })).actions).toEqual(["openNoteSettings"]);
  });
});

describe("login item", () => {
  it("is only shown while keep running is on", () => {
    expect(loginView(perms({ keepRunning: false, loginItem: "requiresApproval" }))).toBeNull();
  });

  it("says when starting at login is switched off or failed", () => {
    expect(loginView(perms({ keepRunning: true, loginItem: "enabled" }))?.done).toBe(true);
    expect(loginView(perms({ keepRunning: true, loginItem: "requiresApproval" }))?.actions).toEqual(["openLoginItems"]);
    expect(loginView(perms({ keepRunning: true, loginItem: "notRegistered" }))?.actions).toEqual(["retryLogin"]);
  });
});

// Every combination the backend can report, kept consistent with how it
// reports them: a helper answers only when enabled, and then has no problem
// and a known grant.
function* everyState(): Generator<Permissions> {
  const helpers: HelperStatus[] = ["notRegistered", "requiresApproval", "enabled", "unavailable"];
  const notes: NotesStatus[] = ["notDetermined", "denied", "authorized", "provisional", "unavailable"];
  const logins: HelperStatus[] = ["notRegistered", "requiresApproval", "enabled", "unavailable"];
  for (const helper of helpers)
    for (const answer of helper === "enabled" ? ["running", "outdated", "notRunning", "notAdmin", "refused"] : ["none"])
      for (const helperFda of answer === "running" || answer === "outdated" ? [true, false] : [null])
        for (const fullDiskAccess of [true, false])
          for (const notifications of notes)
            for (const keepRunning of [true, false])
              for (const loginItem of logins)
                for (const ok of [true, false])
                  yield {
                    helper,
                    helperRunning: answer === "running" || answer === "outdated",
                    helperProblem: (answer === "running" || answer === "none" ? "" : answer) as HelperProblem,
                    helperError: answer === "running" || answer === "none" ? "" : "error",
                    fullDiskAccess,
                    helperFullDiskAccess: helperFda,
                    notifications,
                    keepRunning,
                    loginItem,
                    location: { path: ok ? "/Applications/Mohtaat.app" : "/Volumes/M/Mohtaat.app", ok, diskImage: !ok, translocated: false },
                  };
}

// The actions Setup.svelte draws a control for on each step.
const drawn: Record<string, Action[]> = {
  welcome: ["move"],
  helper: ["remove", "toWelcome", "approve", "install"],
  fda: ["openFda", "restartHelper", "toHelper"],
  notes: ["openNoteSettings", "allowNotes"],
  login: ["openLoginItems", "retryLogin"],
};

const target: Partial<Record<Action, number>> = { toWelcome: STEP.welcome, toHelper: STEP.helper };

function noDeadEnd(where: string, v: StepView, p: Permissions) {
  const ctx = `${where} in ${JSON.stringify(p)}`;
  // Something to do, already done, or a reason nothing can be done here.
  expect(v.done || v.actions.length > 0 || !!v.blocked, ctx).toBe(true);
  // A reason is only given when there is nothing to do.
  if (v.blocked) expect(v.actions, ctx).toEqual([]);
  expect(v.status.length > 0 || where === "welcome", ctx).toBe(true);
  for (const a of v.actions) expect(drawn[where], `${ctx}: ${a}`).toContain(a);
  // A link to another step lands on one that offers something.
  for (const a of v.actions) {
    const to = target[a];
    if (to === undefined) continue;
    const there = stepView(to, p);
    expect(there.done, `${ctx}: ${a} leads to a finished step`).toBe(false);
    expect(there.actions.length, `${ctx}: ${a} leads to a step with nothing to do`).toBeGreaterThan(0);
  }
}

describe("every state the backend can report", () => {
  const states = [...everyState()];

  it("covers them all", () => {
    // 3 helpers that are not enabled, each one way, plus enabled 7 ways
    // (running or out of date, each with or without access, or one of 3
    // problems); times the rest: 2 × 5 × 2 × 4 × 2.
    expect(states.length).toBe((3 + 7) * 2 * 5 * 2 * 4 * 2);
  });

  it("leaves no step without a way forward", () => {
    for (const p of states) {
      noDeadEnd("welcome", stepView(STEP.welcome, p), p);
      noDeadEnd("helper", stepView(STEP.helper, p), p);
      noDeadEnd("fda", stepView(STEP.fda, p), p);
      noDeadEnd("notes", stepView(STEP.notes, p), p);
      const login = loginView(p);
      if (login) noDeadEnd("login", login, p);
      expect(stepView(STEP.scan, p).done).toBe(true);
    }
  });

  it("agrees with itself", () => {
    for (const p of states) {
      const ctx = JSON.stringify(p);
      const helperOn = p.helper === "enabled" && p.helperRunning;
      // An out-of-date helper answers, but the step is not done until it is
      // replaced.
      expect(helperStep(p).done, ctx).toBe(helperOn && p.helperProblem !== "outdated");
      expect(fdaStep(p).done, ctx).toBe(fdaDone(p));
      // A restart needs a helper that answers, and only helps without access.
      if (fdaStep(p).actions.includes("restartHelper")) {
        expect(helperOn && p.helperFullDiskAccess === false, ctx).toBe(true);
      }
      // Settings are only opened for a program that still needs access.
      if (fdaStep(p).actions.includes("openFda")) expect(fdaDone(p), ctx).toBe(false);
      // Moving is offered exactly when Mohtaat is somewhere it cannot stay.
      expect(stepView(STEP.welcome, p).actions.includes("move"), ctx).toBe(!p.location.ok);
    }
  });
});
