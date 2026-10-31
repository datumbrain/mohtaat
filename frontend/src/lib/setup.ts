// What each step of the setup guide shows and offers, worked out from the
// permissions the app reports (app.go Permissions). Setup.svelte draws these;
// keeping the decisions here lets every combination of states be tested
// without rendering (setup.test.ts), so no step can leave the user with
// nothing to do but skip.

import type { HelperProblem, Permissions } from "./audit";

// The guide's steps.
export const STEP = { welcome: 0, helper: 1, fda: 2, notes: 3, scan: 4 } as const;
export const LAST_STEP = STEP.scan;

// Everything a step can offer. Setup.svelte maps each to a button or link.
export type Action =
  | "move" // copy Mohtaat into Applications and reopen it
  | "install" // register the helper
  | "approve" // open Login Items to approve the helper
  | "remove" // unregister the helper
  | "toWelcome" // go back to the step that moves Mohtaat
  | "toHelper" // go to the helper step
  | "openFda" // open Full Disk Access with the program to add shown in Finder
  | "restartHelper" // make a running helper pick up a new grant
  | "allowNotes" // the system prompt
  | "openNoteSettings" // Notifications in System Settings
  | "openLoginItems" // Login Items, for the login agent
  | "retryLogin"; // register the login agent again

export type Tone = "on" | "off" | "warn";

export type StepView = {
  // Set up (or decided), which turns "Skip for now" into "Continue".
  done: boolean;
  // The status pill next to the step's title.
  status: string;
  tone: Tone;
  // What the user can do, most useful first.
  actions: Action[];
  // Why there is nothing to do here, when there are no actions and the step
  // is not done: something only the installed app or a newer macOS can do.
  blocked?: string;
};

// The helper is approved and answering.
export const helperOk = (p: Pick<Permissions, "helper" | "helperRunning">) =>
  p.helper === "enabled" && p.helperRunning;

// What to tell the user when an approved helper does not answer.
export const problemText: Record<Exclude<HelperProblem, "">, string> = {
  notRunning:
    "The helper is approved but not running. It normally starts within a few seconds. If this stays, remove it and install it again; a copy of Mohtaat that is not signed with Datum Brain's Developer ID cannot run it at all.",
  notAdmin:
    "The helper only answers administrators, and this account is a standard user. Use Mohtaat from an administrator account, or skip this step: checks that need admin rights are then skipped.",
  refused:
    "The helper refused this copy of Mohtaat: it answers only Mohtaat signed by Datum Brain. Install the helper again from the copy in Applications.",
  outdated:
    "The helper running is not the one from this copy of Mohtaat: an older version, or one from another copy of the app. Restarting it did not help. Remove it and install it again, and delete any other copy of Mohtaat.",
};

export function helperStep(p: Permissions): StepView {
  if (p.helper === "enabled") {
    if (p.helperRunning && p.helperProblem !== "outdated") return { done: true, status: "On", tone: "on", actions: ["remove"] };
    const status =
      p.helperProblem === "notAdmin"
        ? "Admins only"
        : p.helperProblem === "refused"
          ? "Refused"
          : p.helperProblem === "outdated"
            ? "Out of date"
            : "Not running";
    return { done: false, status, tone: "warn", actions: ["remove"] };
  }
  // Registered from a copy that can go away, it would stop working with it.
  if (!p.location.ok && p.helper !== "unavailable") {
    return { done: false, status: "Not installed", tone: "off", actions: ["toWelcome"] };
  }
  switch (p.helper) {
    case "requiresApproval":
      return { done: false, status: "Waiting for approval", tone: "off", actions: ["approve"] };
    case "notRegistered":
      return { done: false, status: "Not installed", tone: "off", actions: ["install"] };
  }
  return {
    done: false,
    status: "Not available here",
    tone: "off",
    actions: [],
    blocked:
      "The helper ships inside the installed app and needs macOS 13 or later. Without it, admin checks are skipped; any check's page can still run them once with your password.",
  };
}

// Which program needs Full Disk Access: whichever reads the privacy
// databases. The helper does while it is on (for the background checks and
// for scans the app asks it to collect); the app only without it.
// Loosely typed: App.svelte passes the backend's Current as well.
export const fdaFor = (p: { helper: string }): "helper" | "app" => (p.helper === "enabled" ? "helper" : "app");

export const fdaDone = (p: { helper: string; fullDiskAccess: boolean; helperFullDiskAccess?: boolean | null }) =>
  fdaFor(p) === "helper" ? p.helperFullDiskAccess === true : p.fullDiskAccess;

export function fdaStep(p: Permissions): StepView {
  if (fdaFor(p) === "app") {
    return p.fullDiskAccess
      ? { done: true, status: "Granted", tone: "on", actions: [] }
      : { done: false, status: "Not granted", tone: "off", actions: ["openFda"] };
  }
  // The helper has to answer to say whether it has access.
  if (!p.helperRunning) return { done: false, status: "Helper not answering", tone: "warn", actions: ["toHelper"] };
  if (p.helperFullDiskAccess) return { done: true, status: "Granted", tone: "on", actions: [] };
  // macOS applies a grant when a program starts, so one made while the
  // helper was running needs a restart to show.
  return { done: false, status: "Not granted", tone: "off", actions: ["openFda", "restartHelper"] };
}

export const notesOn = (p: Pick<Permissions, "notifications">) =>
  p.notifications === "authorized" || p.notifications === "provisional";

export function notesStep(p: Permissions): StepView {
  // Either choice on the step counts: allowing notifications, or keeping
  // Mohtaat running for them.
  const decided = notesOn(p) || p.keepRunning;
  switch (p.notifications) {
    case "authorized":
      return { done: true, status: "Allowed", tone: "on", actions: [] };
    case "provisional":
      return { done: true, status: "Allowed quietly", tone: "on", actions: [] };
    case "denied":
      return { done: decided, status: "Off", tone: "off", actions: ["openNoteSettings"] };
    case "notDetermined":
      return { done: decided, status: "Not asked yet", tone: "off", actions: ["allowNotes"] };
  }
  return {
    done: decided,
    status: "Not available here",
    tone: "off",
    actions: [],
    blocked: "Notifications work from the installed app.",
  };
}

// Starting at login, shown under "Keep running in the menu bar" while it is
// on; null while it is off.
export function loginView(p: Permissions): StepView | null {
  if (!p.keepRunning) return null;
  switch (p.loginItem) {
    case "enabled":
      return { done: true, status: "Starts at login", tone: "on", actions: [] };
    case "requiresApproval":
      return { done: false, status: "Switched off in Login Items", tone: "warn", actions: ["openLoginItems"] };
    case "notRegistered":
      return { done: false, status: "Not set to start at login", tone: "warn", actions: ["retryLogin"] };
  }
  return {
    done: false,
    status: "Not available here",
    tone: "off",
    actions: [],
    blocked: "Starting at login works from the installed app on macOS 13 or later.",
  };
}

export function welcomeStep(p: Permissions): StepView {
  return p.location.ok
    ? { done: true, status: "", tone: "on", actions: [] }
    : { done: false, status: "Not in Applications", tone: "warn", actions: ["move"] };
}

// The view of any step; the last one, the first scan, has nothing to set up.
export function stepView(step: number, p: Permissions): StepView {
  switch (step) {
    case STEP.welcome:
      return welcomeStep(p);
    case STEP.helper:
      return helperStep(p);
    case STEP.fda:
      return fdaStep(p);
    case STEP.notes:
      return notesStep(p);
  }
  return { done: true, status: "", tone: "on", actions: [] };
}
