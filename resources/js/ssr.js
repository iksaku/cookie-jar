import "./ssr-globals.js";
import "formdata-polyfill/FormData.js";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import { createInertiaApp } from "@inertiajs/vue3";
import options from "./inertia.js";

// No @inertiajs/vue3/server: the Rust process hosts V8, not a Node HTTP server.
globalThis.renderPage = async (page) => {
    const errors = [];
    const result = await createInertiaApp({
        ...options,
        page,
        render: renderToString,
        setup({ App, props, plugin }) {
            const app = createSSRApp({ render: () => h(App, props) }).use(plugin);
            // Vue otherwise swallows render failures and can return incomplete HTML.
            app.config.errorHandler = (error) => errors.push(error);
            return app;
        },
    });
    if (errors.length) throw errors[0];
    return result;
};
