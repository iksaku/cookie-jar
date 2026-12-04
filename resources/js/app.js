import { createApp, createSSRApp, h } from "vue";
import { createInertiaApp } from "@inertiajs/vue3";
import options from "./inertia.js";
import "../css/app.css";

createInertiaApp({
    ...options,
    setup({ el, App, props, plugin }) {
        const create = el.hasAttribute("data-server-rendered")
            ? createSSRApp
            : createApp;
        create({ render: () => h(App, props) })
            .use(plugin)
            .mount(el);
    },
});
