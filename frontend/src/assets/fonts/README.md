# Vendored fonts

Mohtaat ships offline, so all three typefaces are committed here rather than
loaded from a CDN. Vite fingerprints them into `frontend/dist` at build time
and `main.go` embeds that directory, so nothing is fetched at runtime.

## Instrument Serif — the heading voice

- `InstrumentSerif-Regular-latin.woff2` — the Google Fonts latin subset,
  weight 400.
- Designed by Rodrigo Fuenzalida and Jordan Egstad (Instrument).
- Taken from the `@fontsource/instrument-serif` package.
- **Licence:** SIL Open Font Licence 1.1 — see `OFL.txt` in this directory.

## Work Sans — the sans voice

- `WorkSans-{Regular,Medium,SemiBold}-latin.woff2` — the Google Fonts latin
  subset, weights 400, 500 and 600.
- Designed by Wei Huang.
- Taken from the `@fontsource/work-sans` package.
- **Licence:** SIL Open Font Licence 1.1 — see `OFL.txt` in this directory.

## Space Mono — the measured voice

- `SpaceMono-{Regular,Bold}-{latin,latin-ext}.woff2` — the Google Fonts
  latin and latin-ext subsets, weights 400 and 700.
- Designed by Colophon Foundry.
- Downloaded from the `fonts.gstatic.com` URLs served by
  `https://fonts.googleapis.com/css2?family=Space+Mono:wght@400;700`
  (`google/fonts` itself only publishes `.ttf`).
- **Licence:** SIL Open Font Licence 1.1 — see `OFL.txt` in this directory.
- The two subsets are declared with their `unicode-range`s in `style.css`;
  anything outside them (CJK in a file path, say) falls through to the system
  monospace stack.
