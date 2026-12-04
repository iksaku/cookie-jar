import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
    document.getElementById("app")?.__vue_app__?.unmount();
    document.body.innerHTML = "";
    vi.restoreAllMocks();
});

it.each([
    ["Login", {}, "Qué gusto verte.", true],
    ["Dashboard", { name: "Ana <&>", photos: [] }, "Mis galletas.", true],
    ["Dashboard", { name: "Beatriz", photos: [
        { id: 23, url: "/photos/23", created_at: "2026-12-04T00:00:00Z" },
    ] }, "Mis galletas.", true],
    ["Error", { error: { status: 404, message: "No encontrado" } }, "No pudimos abrir esta página.", true],
    ["Login", {}, "Qué gusto verte.", false],
])("renders %s with props %j and preserves SSR nodes", async (component, props, heading, ssr) => {
    vi.resetModules();
    const error = vi.spyOn(console, "error");
    const warn = vi.spyOn(console, "warn");
    const page = { component, props: { errors: {}, ...props }, url: "/", version: "test" };
    if (ssr) {
        // Run the bundled renderer without Node/DOM globals, like the embedded V8 host.
        const context = {};
        runInNewContext(readFileSync("bootstrap/ssr/renderer.js", "utf8"), context);
        const rendered = await context.renderPage(page);
        document.body.innerHTML = rendered.body;
    } else {
        document.body.innerHTML = `<script type="application/json" data-page="app">${JSON.stringify(page)}</script><div id="app"></div>`;
    }
    const before = [...document.querySelectorAll("h1, button, input, article, a")];
    if (ssr) expect(document.querySelector("h1").textContent).toBe(heading);
    else expect(before).toHaveLength(0);
    await import("../../resources/js/app.js");
    await vi.waitFor(() => expect(document.getElementById("app").__vue_app__).toBeDefined());
    expect(document.querySelector("h1")?.textContent).toBe(heading);
    if (ssr) {
        const after = [...document.querySelectorAll("h1, button, input, article, a")];
        expect(after).toHaveLength(before.length);
        after.forEach((node, index) => expect(node).toBe(before[index]));
    }
    if (component === "Dashboard") {
        expect(document.querySelector(".greeting").textContent).toBe(`Hola, ${props.name}`);
        expect(document.querySelectorAll("[data-photo-id]").length).toBe(props.photos.length);
    }
    expect(error).not.toHaveBeenCalled();
    expect(warn).not.toHaveBeenCalled();
}, 15_000);
