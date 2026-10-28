<!-- The Mohtaat mark: a padlock on an ink disc inside a faint ring, in the
     same ink-tile language as dedup and Scan PII. Drawn from the artwork
     "Group 11 (1).svg" with black swapped for the ink colour and white for
     the page colour, so it flips with the theme. With animate, the whole
     mark pulses, for an audit in progress. -->
<script lang="ts">
  export let animate = false;
</script>

<svg viewBox="0 0 1176 1176" fill="none" aria-hidden="true" class:animate {...$$restProps}>
  <circle cx="588" cy="588" r="588" fill="currentColor" fill-opacity="0.15" />
  <circle cx="588" cy="588" r="402.965" fill="currentColor" />
  <path d="M490.685 495.962C463.812 495.962 442.027 517.747 442.027 544.62V706.811C442.027 733.683 463.812 755.468 490.685 755.468H685.314C712.187 755.468 733.971 733.683 733.971 706.811V544.62C733.971 517.747 712.187 495.962 685.314 495.962H490.685Z" fill="var(--paper)" />
  <path d="M533.89 431.086C524.933 431.086 517.671 438.347 517.671 447.305V518.315H485.233V447.305C485.233 420.432 507.018 398.648 533.89 398.648H638.292C665.165 398.648 686.95 420.432 686.95 447.305V518.315H654.511V447.305C654.511 438.347 647.25 431.086 638.292 431.086H533.89Z" fill="var(--paper)" />
</svg>

<style>
  svg { display: block; color: var(--ink); }
  .animate { animation: swell 1.5s ease-in-out infinite; }
  @keyframes swell { 0%, 100% { transform: scale(1); opacity: 1; } 40% { transform: scale(0.92); opacity: 0.6; } }
</style>
