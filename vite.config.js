import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import laravel from "laravel-vite-plugin";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
    plugins: [
        tailwindcss(),
        laravel({
            input: "resources/js/app.js",
            refresh: ["resources/views/**"],
            detectTls: false,
        }),
        vue(),
    ],
    test: { environment: "jsdom", include: ["tests/frontend/**/*.test.js"] },
});
