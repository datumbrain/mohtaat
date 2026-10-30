import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const api = vi.hoisted(() => ({ NotifySettings: vi.fn(), SetNotifySettings: vi.fn() }));
vi.mock("../../wailsjs/go/main/App", () => api);

import NotifySettings from "./NotifySettings.svelte";

type Settings = { level: string; checks: boolean; live: boolean; skipReviewed: boolean };
let saved: Settings;

beforeEach(() => {
  saved = { level: "high", checks: true, live: true, skipReviewed: true };
  api.NotifySettings.mockReset().mockImplementation(async () => ({ ...saved }));
  api.SetNotifySettings.mockReset().mockImplementation(async (s: Settings) => {
    if (s.level !== "off" && !s.checks && !s.live) throw "choose at least one source, or turn notifications off";
    saved = { ...s };
  });
});
afterEach(cleanup);

const level = (name: string) => screen.getByRole("radio", { name });
const box = (name: RegExp) => screen.getByRole("checkbox", { name }) as HTMLInputElement;

describe("notification settings", () => {
  it("shows what is saved, high only by default", async () => {
    render(NotifySettings);
    await waitFor(() => expect(level("High only").getAttribute("aria-checked")).toBe("true"));
    expect(level("High and medium").getAttribute("aria-checked")).toBe("false");
    expect(box(/Background checks/).checked).toBe(true);
    expect(box(/Live activity/).checked).toBe(true);
    expect(box(/Skip findings I know/).checked).toBe(true);
  });

  it("saves a level as soon as it is picked", async () => {
    render(NotifySettings);
    await fireEvent.click(await screen.findByRole("radio", { name: "High and medium" }));
    expect(api.SetNotifySettings).toHaveBeenCalledWith({ level: "medium", checks: true, live: true, skipReviewed: true });
    await waitFor(() => expect(level("High and medium").getAttribute("aria-checked")).toBe("true"));
    expect(screen.getByText(/Expect more of them/)).toBeTruthy();
  });

  it("saves each switch", async () => {
    render(NotifySettings);
    await screen.findByRole("radio", { name: "Off" });
    await fireEvent.click(box(/Live activity/));
    expect(api.SetNotifySettings).toHaveBeenLastCalledWith({ level: "high", checks: true, live: false, skipReviewed: true });
    await waitFor(() => expect(api.SetNotifySettings).toHaveBeenCalledTimes(1));
    await fireEvent.click(box(/Skip findings I know/));
    await waitFor(() => expect(saved.skipReviewed).toBe(false));
  });

  it("greys the switches out when off", async () => {
    render(NotifySettings);
    await fireEvent.click(await screen.findByRole("radio", { name: "Off" }));
    await waitFor(() => expect(box(/Background checks/).disabled).toBe(true));
    expect(box(/Live activity/).disabled).toBe(true);
    expect(screen.getByText(/No notifications/)).toBeTruthy();
  });

  it("puts a refused change back and says why", async () => {
    saved.live = false;
    render(NotifySettings);
    await screen.findByRole("radio", { name: "Off" });
    // Turning off the last source while notifications are on.
    await fireEvent.click(box(/Background checks/));
    expect((await screen.findByRole("alert")).textContent).toContain("choose at least one source");
    await waitFor(() => expect(box(/Background checks/).checked).toBe(true));
    expect(saved.checks).toBe(true);
  });
});
