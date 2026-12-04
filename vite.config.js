import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import laravel from "laravel-vite-plugin";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig(({ isSsrBuild }) => ({
    publicDir: false,
    plugins: [
        tailwindcss(),
        !isSsrBuild &&
            laravel({
                input: "resources/js/app.js",
                refresh: ["resources/views/**"],
                detectTls: false,
            }),
        vue(),
    ],
    define: isSsrBuild
        ? { "process.env.NODE_ENV": JSON.stringify("production") }
        : {},
    resolve: {
        // Share the application's Vue runtime, rather than embedding a second one.
        alias: isSsrBuild
            ? {
                  "vue/server-renderer":
                      "@vue/server-renderer/dist/server-renderer.esm-bundler.js",
              }
            : {},
    },
    ssr: { noExternal: true, target: "webworker" },
    build: isSsrBuild
        ? {
              outDir: "bootstrap/ssr",
              rolldownOptions: {
                  output: { format: "iife", entryFileNames: "renderer.js" },
              },
          }
        : {},
    test: { environment: "jsdom", include: ["tests/frontend/**/*.test.js"] },
}));
