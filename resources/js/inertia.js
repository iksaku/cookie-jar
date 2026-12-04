const pages = import.meta.glob("./pages/*.vue", { eager: true });

export default {
    title: (title) => `${title} · Cookie Jar`,
    resolve: (name) => pages[`./pages/${name}.vue`],
};
