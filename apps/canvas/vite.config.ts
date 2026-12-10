import path from "node:path";
import { defineConfig, type PluginOption } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { viteSingleFile } from "vite-plugin-singlefile";

export default defineConfig(({ command, mode }) => {
  const isEmbed = mode === "embed";
  const isDemo = mode === "demo";
  const enableDevPreview = command === "serve" || isDemo;

  let devGlassEntry = path.resolve(
    __dirname,
    "../../packages/ui-react/src/primitives/dev-liquid-glass/noop.tsx"
  );
  let devHostEntry = path.resolve(__dirname, "src/bootstrap/devNativeModulesNoop.ts");
  if (enableDevPreview) {
    devGlassEntry = path.resolve(
      __dirname,
      "../../packages/ui-react/src/primitives/dev-liquid-glass/index.ts"
    );
    devHostEntry = path.resolve(__dirname, "src/bootstrap/devNativeModules.ts");
  }

  let outDir = "dist";
  if (isDemo) {
    outDir = path.resolve(__dirname, "../../design/dist-demo");
  }

  const plugins: PluginOption[] = [
    react({
      babel: {
        plugins: [["babel-plugin-react-compiler", {}]],
      },
    }),
    tailwindcss(),
  ];
  if (isDemo) {
    plugins.push(viteSingleFile());
  }

  return {
    resolve: {
      alias: {
        "@solir/dev-liquid-glass": devGlassEntry,
        "@solir/dev-host-modules": devHostEntry,
      },
    },
    plugins,
    server: {
      port: 5173,
    },
    build: {
      outDir,
      emptyOutDir: true,
      sourcemap: !isEmbed && !isDemo,
    },
  };
});
