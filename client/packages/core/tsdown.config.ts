import { defineConfig } from "tsdown";

const shared = {
  outDir: "dist",
  format: ["esm", "cjs"] as ("esm" | "cjs")[],
  unbundle: false,
  minify: true,
  sourcemap: false,
  // cjsReexport previously emitted dist/index.d.cts that only re-exported
  // index.d.mts, but with tsdown 0.22.x the ESM .d.mts pass was skipped, so the
  // CJS declaration failed to resolve. Emitting both declaration trees works
  // reliably and keeps the package exports map satisfied.
  dts: true,
  platform: "node" as "node" | "neutral" | "browser",
  fixedExtension: true,
};

export default defineConfig({
  ...shared,
  entry: { index: "index.ts" },
  clean: true,
});
