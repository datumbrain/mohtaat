import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const api = vi.hoisted(() => ({
  UpdateCheck: vi.fn(),
  SetUpdateCheck: vi.fn(),
  CheckForUpdate: vi.fn(),
  DownloadUpdate: vi.fn(),
  Reveal: vi.fn(),
}));
vi.mock("../../wailsjs/go/main/App", () => api);
vi.mock("../../wailsjs/runtime/runtime", () => ({ EventsOn: () => () => {} }));

import Updates from "./Updates.svelte";

const newer = { current: "v1.0.6.261101", latest: "v1.0.7.261102", available: true, dev: false, released: "", size: 7_016_298 };
let pref: string;

beforeEach(() => {
  pref = "";
  api.UpdateCheck.mockReset().mockImplementation(async () => pref);
  api.SetUpdateCheck.mockReset().mockImplementation(async (on: boolean) => void (pref = on ? "always" : ""));
  api.CheckForUpdate.mockReset().mockResolvedValue(newer);
  api.DownloadUpdate.mockReset().mockResolvedValue("/Users/x/Downloads/mohtaat-v1.0.7.261102-arm64.dmg");
});
afterEach(cleanup);

const always = () => screen.getByRole("checkbox", { name: /Always check for updates/ }) as HTMLInputElement;

describe("update dialog", () => {
  it("asks first and checks nothing until told to", async () => {
    render(Updates, { start: "ask" });
    expect(screen.getByText("Check for updates?")).toBeTruthy();
    await waitFor(() => expect(api.UpdateCheck).toHaveBeenCalled());
    expect(api.CheckForUpdate).not.toHaveBeenCalled();
    expect(always().checked).toBe(false);
  });

  it("saves always-check as soon as it is ticked", async () => {
    render(Updates, { start: "ask" });
    await fireEvent.click(always());
    expect(api.SetUpdateCheck).toHaveBeenCalledWith(true);
    await waitFor(() => expect(always().checked).toBe(true));
  });

  it("shows a ticked box when always-check is saved", async () => {
    pref = "always";
    render(Updates, { start: "ask" });
    await waitFor(() => expect(always().checked).toBe(true));
  });

  it("checks, offers the download and says what to do once it is open", async () => {
    render(Updates, { start: "ask" });
    await fireEvent.click(screen.getByRole("button", { name: "Check now" }));
    expect(await screen.findByText("A new version is out")).toBeTruthy();
    expect(screen.getByText(/7\.0 MB/)).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Download" }));
    expect(await screen.findByText("Ready to install")).toBeTruthy();
    expect(api.DownloadUpdate).toHaveBeenCalledOnce();
  });

  it("says when Mohtaat is up to date", async () => {
    api.CheckForUpdate.mockResolvedValue({ ...newer, latest: newer.current, available: false });
    render(Updates, { start: "check" });
    expect(await screen.findByText("Mohtaat is up to date")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Download" })).toBeNull();
  });

  it("offers to try again when the check fails", async () => {
    api.CheckForUpdate.mockRejectedValueOnce("could not reach the update server");
    render(Updates, { start: "check" });
    expect(await screen.findByText("could not reach the update server")).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("A new version is out")).toBeTruthy();
  });

  it("hands back a put-off update so the sidebar can point at it", async () => {
    const { component } = render(Updates, { start: "found", found: newer });
    const closed = vi.fn();
    component.$on("close", (e: CustomEvent) => closed(e.detail));
    await fireEvent.click(screen.getByRole("button", { name: "Later" }));
    expect(closed).toHaveBeenCalledWith(newer);
  });
});
