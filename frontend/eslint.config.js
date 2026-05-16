import svelte from "eslint-plugin-svelte";
import tseslint from "typescript-eslint";

export default [
  ...tseslint.configs.recommended,
  ...svelte.configs["flat/recommended"],
  {
    files: ["**/*.svelte"],
    languageOptions: {
      parserOptions: {
        parser: tseslint.parser,
      },
    },
  },
  {
    rules: {
      // eslint-plugin-svelte 3.x introduced this rule requiring goto(resolve('/path')).
      // Adoption is a separate concern from this M3/Svelte 5 migration.
      "svelte/no-navigation-without-resolve": "off",
    },
  },
  {
    ignores: [
      "build/**",
      ".svelte-kit/**",
      "coverage/**",
      "node_modules/**",
      "*.d.ts",
    ],
  },
];
