import { defineConfig, lazyPlugins } from "vite-plus";
import solid from "vite-plugin-solid";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  fmt: {},
  lint: {
    jsPlugins: [{ name: "vite-plus", specifier: "vite-plus/oxlint-plugin" }],
    rules: { "vite-plus/prefer-vite-plus-imports": "error" },
    options: { typeAware: true, typeCheck: true },
  },
  plugins: lazyPlugins(() => [solid(), tailwindcss()]),
  test: {
    environment: "happy-dom",
    isolate: false,
    coverage: {
      include: ["src/lib/**", "src/api/**"],
    },
  },
  server: {
    port: 9557,
    proxy: {
      // Forward API calls to the Go server (no CORS middleware on the server).
      "/api": {
        target: "http://localhost:52015",
        changeOrigin: true,
      },
    },
  },
});
