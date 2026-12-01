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
  // cjsReexport emits dist/index.d.cts (required by the package exports map)
  // and avoids the extra cjsDts build pass, which races on dist/index.cjs.
  dts: { cjsReexport: true },
  platform: "node",
  fixedExtension: true,
});
