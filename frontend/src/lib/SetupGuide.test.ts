import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Permissions } from "./audit";

// The Go side, as the guide sees it. state is what Permissions() answers;
// each action changes it the way the real backend would.
let state: Permissions;
const api = vi.hoisted(() => ({
  Permissions: vi.fn(),
  InstallHelper: vi.fn(),
  RemoveHelper: vi.fn(),
  MoveToApplications: vi.fn(),
  OpenFullDiskAccess: vi.fn(),
  OpenLoginItems: vi.fn(),
  OpenNotificationSettings: vi.fn(),
  RequestNotifications: vi.fn(),
  RestartHelper: vi.fn(),
  RevealApp: vi.fn(),
  RevealHelper: vi.fn(),
  SetKeepRunning: vi.fn(),
  NotifySettings: vi.fn(),
  SetNotifySettings: vi.fn(),
}));
vi.mock("../../wailsjs/go/main/App", () => api);

import Setup from "./Setup.svelte";

const fresh = (): Permissions => ({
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
});

beforeEach(() => {
  state = fresh();
  for (const fn of Object.values(api)) fn.mockReset().mockResolvedValue(undefined);
  api.Permissions.mockImplementation(async () => structuredClone(state));
  api.NotifySettings.mockResolvedValue({ level: "high", checks: true, live: true, skipReviewed: true });
  api.InstallHelper.mockImplementation(async () => {
    state.helper = "requiresApproval";
    return state.helper;
  });
  api.SetKeepRunning.mockImplementation(async (on: boolean) => {
    state.keepRunning = on;
    state.loginItem = on ? "enabled" : "notRegistered";
  });
  api.RequestNotifications.mockImplementation(async () => {
    state.notifications = "authorized";
    return state.notifications;
  });
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function open(step: number, over: Partial<Permissions> = {}) {
  Object.assign(state, over);
  const finish = vi.fn();
  const r = render(Setup, { props: { step } });
  r.component.$on("finish", (e: CustomEvent) => finish(e.detail));
  return { ...r, finish };
}

// The forward button shows one of two labels; the other is kept, hidden, so
// the button keeps its width.
const forward = (container: HTMLElement) =>
  container.querySelector('.nav .btn.primary [aria-hidden="false"]')?.textContent;
const status = () => screen.getByTestId("status").textContent;
const kicker = (container: HTMLElement) => container.querySelector(".kicker")?.textContent;

describe("notifications step", () => {
  it("turns Skip into Continue when Keep running is ticked", async () => {
    // As reported: notifications refused, then the box ticked.
    const { container } = open(3, { notifications: "denied" });
    const box = await screen.findByRole("checkbox", { name: /Keep running in the menu bar/ });
    expect(forward(container)).toBe("Skip for now");

    await fireEvent.click(box);
    expect(api.SetKeepRunning).toHaveBeenCalledWith(true);
    await waitFor(() => expect(forward(container)).toBe("Continue"));
    expect(screen.getByTestId("login").textContent).toContain("Starts at login");
  });

  it("asks macOS once, then shows it allowed", async () => {
    const { container } = open(3);
    await fireEvent.click(await screen.findByRole("button", { name: "Allow notifications" }));
    expect(api.RequestNotifications).toHaveBeenCalledOnce();
    await waitFor(() => expect(status()).toBe("Allowed"));
    expect(forward(container)).toBe("Continue");
  });

  it("sends a refusal to System Settings", async () => {
    open(3, { notifications: "denied" });
    await fireEvent.click(await screen.findByRole("button", { name: /Turn them on in System Settings/ }));
    expect(api.OpenNotificationSettings).toHaveBeenCalledOnce();
  });

  it("points at Login Items when starting at login is switched off", async () => {
    open(3, { keepRunning: true, loginItem: "requiresApproval" });
    expect((await screen.findByTestId("login")).textContent).toContain("Switched off in Login Items");
    await fireEvent.click(screen.getByRole("button", { name: "Open Login Items" }));
    expect(api.OpenLoginItems).toHaveBeenCalledOnce();
  });

  it("retries a login item that did not register", async () => {
    open(3, { keepRunning: true, loginItem: "notRegistered" });
    await fireEvent.click(await screen.findByRole("button", { name: "Try again" }));
    expect(api.SetKeepRunning).toHaveBeenCalledWith(true);
  });
});

describe("helper step", () => {
  it("installs, then waits for approval in Login Items", async () => {
    const { container } = open(1);
    await fireEvent.click(await screen.findByRole("button", { name: /Install helper/ }));
    expect(api.InstallHelper).toHaveBeenCalledOnce();
    await waitFor(() => expect(status()).toBe("Waiting for approval"));
    await fireEvent.click(screen.getByRole("button", { name: "Open Login Items" }));
    expect(api.OpenLoginItems).toHaveBeenCalledOnce();
    expect(forward(container)).toBe("Skip for now");
  });

  it("is only done once the helper answers", async () => {
    const { container } = open(1, { helper: "enabled", helperProblem: "notRunning", helperError: "admin helper is not reachable" });
    await waitFor(() => expect(status()).toBe("Not running"));
    expect(screen.queryByText(/Installed, approved and running/)).toBeNull();
    expect(screen.getByText(/admin helper is not reachable/)).toBeTruthy();
    expect(forward(container)).toBe("Skip for now");

    state.helperRunning = true;
    state.helperProblem = "";
    state.helperFullDiskAccess = false;
    await fireEvent.click(screen.getByRole("button", { name: "Remove helper" })); // any action polls again
    await waitFor(() => expect(status()).toBe("On"));
  });

  it("explains a standard account", async () => {
    open(1, { helper: "enabled", helperProblem: "notAdmin" });
    expect(await screen.findByText(/only answers administrators/)).toBeTruthy();
  });

  it("sends a copy outside Applications back to the start", async () => {
    const { container } = open(1, { location: { path: "/Volumes/M/Mohtaat.app", ok: false, diskImage: true, translocated: false } });
    await fireEvent.click(await screen.findByRole("button", { name: "Back to the start" }));
    expect(screen.getByTestId("move")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Install helper/ })).toBeNull();
    expect(kicker(container)).toBeUndefined();
  });
});

describe("Full Disk Access step", () => {
  it("shows the helper in Finder while it is on", async () => {
    const { container } = open(2, { helper: "enabled", helperRunning: true, helperFullDiskAccess: false });
    await fireEvent.click(await screen.findByRole("button", { name: "Open settings" }));
    expect(api.OpenFullDiskAccess).toHaveBeenCalledOnce();
    // Finder opens once System Settings has.
    await waitFor(() => expect(api.RevealHelper).toHaveBeenCalledOnce());
    expect(api.RevealApp).not.toHaveBeenCalled();
    // The one program asked about is the helper.
    expect(container.querySelector(".grant b")?.textContent).toBe("mohtaatd");
  });

  it("shows the app in Finder without the helper", async () => {
    const { container } = open(2);
    await fireEvent.click(await screen.findByRole("button", { name: "Open settings" }));
    await waitFor(() => expect(api.RevealApp).toHaveBeenCalledOnce());
    expect(api.RevealHelper).not.toHaveBeenCalled();
    expect(container.querySelector(".grant b")?.textContent).toBe("Mohtaat");
    // No restart to offer without a helper.
    expect(screen.queryByRole("button", { name: "Restart the helper" })).toBeNull();
  });

  it("restarts the helper to pick up a grant", async () => {
    open(2, { helper: "enabled", helperRunning: true, helperFullDiskAccess: false });
    api.RestartHelper.mockImplementation(async () => {
      // Gone while launchd starts it again.
      state.helperRunning = false;
      state.helperProblem = "notRunning";
      state.helperFullDiskAccess = null;
    });
    await fireEvent.click(await screen.findByRole("button", { name: "Restart the helper" }));
    expect(api.RestartHelper).toHaveBeenCalledOnce();
    // Not "helper not answering": it is coming back.
    await waitFor(() => expect(status()).toBe("Restarting the helper…"));

    // Back with the grant applied: the next look, at most two seconds on,
    // shows it.
    Object.assign(state, { helperRunning: true, helperProblem: "", helperFullDiskAccess: true });
    await waitFor(() => expect(status()).toBe("Granted"), { timeout: 3000 });
  });

  it("does not wait forever on a helper that does not answer", async () => {
    const { container } = open(2, { helper: "enabled", helperProblem: "notRunning" });
    await waitFor(() => expect(status()).toBe("Helper not answering"));
    await fireEvent.click(screen.getByRole("button", { name: "Go to the helper step" }));
    expect(kicker(container)).toBe("Step 1 of 4");
  });
});

describe("welcome step", () => {
  it("moves a copy run from the disk image", async () => {
    open(0, { location: { path: "/Volumes/M/Mohtaat.app", ok: false, diskImage: true, translocated: false } });
    expect(await screen.findByText(/running from the disk image/)).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Move to Applications" }));
    expect(api.MoveToApplications).toHaveBeenCalledOnce();
  });

  it("shows why a move failed", async () => {
    open(0, { location: { path: "/Volumes/M/Mohtaat.app", ok: false, diskImage: true, translocated: false } });
    api.MoveToApplications.mockRejectedValue("could not copy Mohtaat into Applications. Drag it there in Finder instead");
    await fireEvent.click(await screen.findByRole("button", { name: "Move to Applications" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Drag it there in Finder");
  });

  it("offers nothing to move from Applications", async () => {
    open(0);
    await waitFor(() => expect(api.Permissions).toHaveBeenCalled());
    expect(screen.queryByTestId("move")).toBeNull();
  });
});

describe("the whole guide", () => {
  it("can be walked to the end with nothing granted, and finishes with a scan", async () => {
    const { container, finish } = open(0, { helper: "unavailable", notifications: "unavailable", loginItem: "unavailable" });
    for (const want of ["Step 1 of 4", "Step 2 of 4", "Step 3 of 4", "Step 4 of 4"]) {
      await fireEvent.click(container.querySelector(".nav .btn.primary")!);
      expect(kicker(container)).toBe(want);
    }
    await fireEvent.click(screen.getByRole("button", { name: "Finish" }));
    expect(finish).toHaveBeenCalledWith({ scan: true });
  });

  it("finishes without a scan when the box is cleared", async () => {
    const { finish } = open(4);
    await fireEvent.click(screen.getByRole("checkbox"));
    await fireEvent.click(screen.getByRole("button", { name: "Finish" }));
    expect(finish).toHaveBeenCalledWith({ scan: false });
  });

  it("closes from any step without scanning", async () => {
    for (const step of [0, 1, 2, 3, 4]) {
      const { finish, unmount } = open(step);
      await fireEvent.click(screen.getByRole("button", { name: step === 0 ? "Skip setup" : "Close" }));
      expect(finish).toHaveBeenCalledWith({ scan: false });
      unmount();
    }
  });

  it("offers nothing until the first answer arrives", async () => {
    api.Permissions.mockReturnValue(new Promise(() => {}));
    open(1);
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByTestId("status")).toBeNull();
    expect(screen.queryByRole("button", { name: /Install helper/ })).toBeNull();
    // A placeholder must not read as "not available".
    expect(screen.queryByText(/ships inside the installed app/)).toBeNull();
  });

  it("does not pile up questions behind a slow answer", async () => {
    vi.useFakeTimers();
    api.Permissions.mockReturnValue(new Promise(() => {}));
    open(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(api.Permissions).toHaveBeenCalledOnce();
  });

  it("stops asking on the last step", async () => {
    vi.useFakeTimers();
    open(4);
    await vi.advanceTimersByTimeAsync(10_000);
    // The one look on opening, and no polling after it.
    expect(api.Permissions).toHaveBeenCalledOnce();
  });
});
