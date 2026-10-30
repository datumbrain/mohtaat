// One 24x24 stroke glyph per check, keyed by check id, for the left rail.
// Each is a list of path data; circles are written as arcs so every icon
// renders from the same <path> loop. A check added later without an entry
// falls back to a plain ring.
const ring = "M12 2a10 10 0 1 0 0 20 10 10 0 1 0 0-20";

export const CHECK_ICONS: Record<string, string[]> = {
  network: [ring, "M2 12h20", "M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"],
  netconfig: ["M5 12.55a11 11 0 0 1 14.08 0", "M1.42 9a16 16 0 0 1 21.16 0", "M8.53 16.11a6 6 0 0 1 6.95 0", "M12 20h.01"],
  ssh: ["m21 2-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0 3 3L22 7l-3-3m-3.5 3.5L19 4"],
  shell: ["m4 17 6-6-6-6", "M12 19h8"],
  privacy: ["M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z", "M12 9a3 3 0 1 0 0 6 3 3 0 1 0 0-6"],
  settings: ["M21 4h-7", "M10 4H3", "M21 12h-9", "M8 12H3", "M21 20h-5", "M12 20H3", "M14 2v4", "M8 10v4", "M16 18v4"],
  launch: ["M6 3l14 9-14 9V3z"],
  btm: ["m12 2 10 5-10 5L2 7l10-5z", "M2 17l10 5 10-5", "M2 12l10 5 10-5"],
  cron: [ring, "M12 6v6l4 2"],
  profiles: ["M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"],
  extensions: ["m7.5 4.27 9 5.15", "M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z", "M3.3 7 12 12l8.7-5", "M12 22V12"],
  unsigned: ["m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3", "M12 9v4", "M12 17h.01"],
  locations: ["M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"],
};

export const HOME_ICON = ["m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M9 22V12h6v10"];

// Lucide "activity": the Live page.
export const LIVE_ICON = ["M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2"];

export const iconFor = (id: string): string[] => CHECK_ICONS[id] ?? [ring];

// Short names for the check list, where the full titles would be cut off.
// The full title stays in the row's tooltip and on the check's own page.
export const SHORT_TITLES: Record<string, string> = {
  settings: "Security",
  network: "Network",
  unsigned: "Unsigned apps",
  locations: "Odd locations",
  launch: "Launch agents",
  btm: "Login items",
  cron: "Cron jobs",
  profiles: "Profiles",
  extensions: "Extensions",
  netconfig: "Proxy & DNS",
  ssh: "SSH keys",
  shell: "Shell files",
  privacy: "Privacy",
};

export const shortTitle = (id: string, title: string): string => SHORT_TITLES[id] ?? title;
