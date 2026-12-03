import { defineConfig } from "tsdown";

export default defineConfig({
  entry: {
    index: "index.ts",
  },
  outDir: "dist",
  format: ["esm", "cjs"],
  unbundle: false,
  // deps: {
  //   alwaysBundle: [/.*/],
  // },
  minify: true,
  clean: true,
  sourcemap: false,
  // cjsReexport previously emitted dist/index.d.cts that only re-exported
  // index.d.mts, but with tsdown 0.22.x the ESM .d.mts pass was skipped, so the
  // CJS declaration failed to resolve. Emitting both declaration trees works
  // reliably and keeps the package exports map satisfied.
  dts: true,
  platform: "node",
  fixedExtension: true,
});
