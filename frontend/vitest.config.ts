import { defineConfig } from "vitest/config";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// Unit tests for the frontend's logic and component tests that render
// Svelte components in jsdom. The Go bindings (wailsjs) are mocked in each
// test, so no app needs to run.
export default defineConfig({
  plugins: [svelte({ hot: false })],
  // Svelte's browser build: the default server-side one renders to strings
  // and never runs onMount.
  resolve: { conditions: ["browser"] },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.ts"],
  },
});
