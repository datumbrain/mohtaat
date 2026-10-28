// Mohtaat only audits macOS, but the UI is also opened in a plain browser
// during development, so the traffic-light room is still keyed off the user
// agent rather than assumed.
export const isMac = /Macintosh|Mac OS X/.test(navigator.userAgent);

// A shortcut hint for tooltips. The handlers accept ⌘ or Ctrl; this only
// changes what is shown.
export const shortcut = (key: string) => (isMac ? `⌘${key}` : `Ctrl+${key}`);
