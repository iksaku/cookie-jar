import { createApp, h } from "vue";
import { createInertiaApp } from "@inertiajs/vue3";
import "../css/app.css";

const pages = import.meta.glob("./pages/*.vue", { eager: true });
createInertiaApp({
    title: (title) => `${title} · Cookie Jar`,
    resolve: (name) => pages[`./pages/${name}.vue`],
    setup({ el, App, props, plugin }) {
        createApp({ render: () => h(App, props) })
            .use(plugin)
            .mount(el);
    },
});
