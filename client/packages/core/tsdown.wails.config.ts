import { defineConfig } from "tsdown";

// The Wails subpath is built separately and after the core entry so the
// optional @wailsio/runtime import never enters the core bundle, and so the
// two CJS entries cannot share a chunk that tsdown's dts pass misparses.
export default defineConfig({
  outDir: "dist",
  format: ["esm", "cjs"],
  unbundle: false,
  minify: true,
  sourcemap: false,
  dts: true,
  platform: "node",
  fixedExtension: true,
  entry: { wails: "wails/index.ts" },
  clean: false,
});
