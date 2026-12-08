import { createApp, createSSRApp, h } from "vue";
import { createInertiaApp } from "@inertiajs/vue3";
import { echo as liveEcho } from "@inertiajs/vue3/echo";
import { configureEcho, echo } from "@laravel/echo-vue";
import options from "./inertia.js";
import "../css/app.css";

createInertiaApp({
    ...options,
    live: liveEcho(),
    setup({ el, App, props, plugin }) {
        const realtime = props.initialPage.props.realtime;
        if (realtime) {
            configureEcho({
                broadcaster: "reverb",
                key: realtime.key,
                wsHost: realtime.host,
                wsPort: realtime.port,
                wssPort: realtime.port,
                forceTLS: realtime.tls,
                enabledTransports: ["ws", "wss"],
                namespace: false,
            });
        }
        const create = el.hasAttribute("data-server-rendered")
            ? createSSRApp
            : createApp;
        create({ render: () => h(App, props) })
            .use(plugin)
            .provide("echo", realtime ? echo : null)
            .mount(el);
    },
});
