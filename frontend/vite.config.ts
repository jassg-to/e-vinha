import { sveltekit } from "@sveltejs/kit/vite";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [sveltekit()],
  // Svelte 5 exports define a 'browser' condition for client-side builds.
  // Without it, Vitest resolves to the SSR bundle and mount() throws.
  // Only applied when VITEST is set so it doesn't affect the SvelteKit build.
  resolve: process.env.VITEST ? { conditions: ["browser"] } : {},
  test: {
    include: ["src/**/*.{test,spec}.{js,ts}"],
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/lib/test-setup.ts"],
    coverage: {
      provider: "v8",
      reporter: ["text", "json"],
      include: ["src/lib/**"],
      exclude: [
        "build/**",
        ".svelte-kit/**",
        "**/*.test.*",
        "**/*.config.*",
        "src/lib/firebase.ts",
        "src/lib/types.ts",
        // M3 components are thin shells over m3-svelte; testable logic lives in
        // $lib/*.ts (admin.ts, nav.ts). Smoke render testing is a follow-up.
        "src/lib/components/**",
      ],
      thresholds: {
        lines: 70,
      },
    },
  },
});
