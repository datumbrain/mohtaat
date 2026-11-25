<!-- The Mohtaat mark: a grid of dots with one that does not belong, grown,
     drifted out of line and amber like a finding. The dots are the ink colour
     and the odd one the medium-severity colour, so both flip with the theme.
     The viewBox is centred on the grid; the odd dot overhangs it.
     scripts/make-icon.py draws the same numbers for the app icon. With
     animate, the whole mark pulses, for an audit in progress. -->
<script lang="ts">
  export let animate = false;
</script>

<svg viewBox="3 3 94 94" fill="none" aria-hidden="true" class:animate {...$$restProps}>
  <g fill="currentColor">
    <circle cx="20" cy="20" r="10.5" />
    <circle cx="50" cy="20" r="10.5" />
    <circle cx="20" cy="50" r="10.5" />
    <circle cx="50" cy="50" r="10.5" />
    <circle cx="80" cy="50" r="10.5" />
    <circle cx="20" cy="80" r="10.5" />
    <circle cx="50" cy="80" r="10.5" />
    <circle cx="80" cy="80" r="10.5" />
  </g>
  <circle cx="84" cy="16" r="13" fill="var(--copy)" />
</svg>

<style>
  svg { display: block; color: var(--ink); }
  .animate { animation: swell 1.5s ease-in-out infinite; }
  @keyframes swell { 0%, 100% { transform: scale(1); opacity: 1; } 40% { transform: scale(0.92); opacity: 0.6; } }
</style>
