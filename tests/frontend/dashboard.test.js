import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { mount, flushPromises } from "@vue/test-utils";
import { http } from "@inertiajs/vue3";
import { HttpResponseError } from "@inertiajs/core";
import Dashboard from "../../resources/js/pages/Dashboard.vue";

// Exercise the installed Inertia useHttp, replacing only its network boundary.
vi.mock("@inertiajs/vue3", async (original) => ({
    ...(await original()),
    Head: { template: "<span />" },
    router: { post: vi.fn(), reload: vi.fn() },
}));
const wrappers = [];
let requests;
const render = (photos = []) => {
    const wrapper = mount(Dashboard, { props: { photos, name: "Jorge" } });
    wrappers.push(wrapper);
    return wrapper;
};
const file = (name) => new File(["png"], name, { type: "image/png" });
const photo = (id) => ({
    id,
    url: `/photos/${id}`,
    created_at: "2026-12-02T00:00:00Z",
});
const saved = (request, image) =>
    request.resolve({ status: 200, headers: {}, data: JSON.stringify(image) });
const failed = (request, status, errors = {}, headers = {}) =>
    request.reject(
        new HttpResponseError("Upload failed", {
            status,
            headers,
            data: JSON.stringify({ errors }),
        }),
    );
const names = (wrapper) =>
    wrapper
        .findAll("[data-upload-name]")
        .map((node) => node.attributes("data-upload-name"));
const drop = (wrapper, files) =>
    wrapper.find("main").trigger("drop", { dataTransfer: { files } });

beforeEach(() => {
    requests = [];
    URL.createObjectURL = vi.fn((file) => `blob:${file.name}`);
    URL.revokeObjectURL = vi.fn();
    HTMLDialogElement.prototype.showModal = function () { this.open = true; };
    HTMLDialogElement.prototype.close = function () { this.open = false; };
    http.setClient({
        request(config) {
            return new Promise((resolve, reject) =>
                requests.push({ ...config, resolve, reject }),
            );
        },
    });
});
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()));

describe("gallery uploads", () => {
    it.each([
        [401, {}, true],
        [403, { "x-csrf-error": "token-mismatch" }, true],
        [403, {}, false],
        [403, { "x-csrf-error": "other" }, false],
    ])("handles %i with headers %j on upload and deletion", async (status, headers, expired) => {
        const wrapper = render([photo(3)]);
        await drop(wrapper, [file("cookie.png")]);
        await wrapper.find(".delete-photo").trigger("click");
        await wrapper.find(".delete-actions .primary").trigger("click");
        failed(requests[0], status, {}, headers);
        failed(requests[1], status, {}, headers);
        await flushPromises();

        expect(wrapper.get('.upload-card [role="alert"]').text()).toContain(
            expired ? "Tu sesión terminó" : "No se pudo subir",
        );
        expect(wrapper.get('dialog [role="alert"]').text()).toContain(
            expired ? "Tu sesión terminó" : "No se pudo confirmar",
        );
    });

    it("confirms deletion, keeps failures retryable, and removes saved uploads on live updates", async () => {
        const wrapper = render([photo(3), photo(4)]);
        const card = wrapper.find('[data-photo-id="4"]');
        await card.find(".delete-photo").trigger("click");
        expect(card.find("dialog").element.open).toBe(true);
        await card.find(".delete-actions .text-button").trigger("click");
        expect(requests).toHaveLength(0);
        expect(wrapper.find(".count").text()).toBe("2");
        await card.find(".delete-photo").trigger("click");
        await card.find(".delete-actions .primary").trigger("click");
        expect(requests[0]).toMatchObject({ method: "delete", url: "/photos/4" });
        expect(card.find(".delete-actions .primary").element.disabled).toBe(true);
        failed(requests[0], 500);
        await flushPromises();
        expect(card.find('[role="alert"]').text()).toContain("No se pudo confirmar");
        expect(wrapper.find(".count").text()).toBe("2");
        await card.find(".delete-actions .primary").trigger("click");
        saved(requests[1], { id: 4 });
        await flushPromises();
        expect(wrapper.find('[data-photo-id="4"]').exists()).toBe(false);
        expect(wrapper.find(".count").text()).toBe("1");
        expect(wrapper.find('[role="status"]').text()).toContain("Foto eliminada");
        await wrapper.setProps({ photos: [photo(4), photo(3)] });
        expect(wrapper.find('[data-photo-id="4"]').exists()).toBe(false);

        await drop(wrapper, [file("new.png")]);
        saved(requests[2], photo(8));
        await flushPromises();
        await wrapper.setProps({ photos: [photo(8), photo(3)] });
        expect(wrapper.findAll('[data-photo-id="8"]')).toHaveLength(1);
        // A deletion in another tab must also remove a card uploaded in this tab.
        await wrapper.setProps({ photos: [photo(3)] });
        expect(wrapper.find('[data-photo-id="8"]').exists()).toBe(false);
        expect(wrapper.find(".count").text()).toBe("1");
        await wrapper.find(".delete-photo").trigger("click");
        await wrapper.find(".delete-actions .primary").trigger("click");
        failed(requests[3], 419);
        await flushPromises();
        expect(wrapper.find('[role="alert"]').text()).toContain("Tu sesión terminó");
        expect(wrapper.find(".count").text()).toBe("1");
        await wrapper.find(".delete-actions .primary").trigger("click");
        failed(requests[4], 404);
        await flushPromises();
        expect(wrapper.find(".empty-state").exists()).toBe(true);
    });

    it("preserves each selected card through out-of-order success, saving, validation errors, new batches and refreshed props", async () => {
        const old = photo(3);
        const wrapper = render([old]);
        const picker = wrapper.find("input[type=file]");
        const click = vi.spyOn(picker.element, "click");
        await wrapper.find(".upload-button").trigger("click");
        expect(click).toHaveBeenCalledOnce();
        Object.defineProperty(picker.element, "files", {
            value: [file("red.png"), file("blue.png"), file("green.png")],
        });
        await picker.trigger("change");
        expect(
            requests.map((request) => request.data.get("photo").name),
        ).toEqual(["red.png", "blue.png", "green.png"]);
        expect(
            requests.every(
                (request) =>
                    request.method === "post" && request.url === "/photos",
            ),
        ).toBe(true);
        const original = wrapper
            .findAll(".upload-card")
            .map((card) => card.element);
        const red = wrapper.find('[data-upload-name="red.png"]');
        const redImage = red.find("img");
        Object.defineProperties(redImage.element, {
            naturalWidth: { value: 400 },
            naturalHeight: { value: 700 },
        });
        await redImage.trigger("load");
        requests[0].onUploadProgress({
            loaded: 37,
            total: 100,
            percentage: 37,
        });
        requests[1].onUploadProgress({
            loaded: 81,
            total: 100,
            percentage: 81,
        });
        await flushPromises();
        expect(
            red.find('[role="progressbar"]').attributes("aria-valuenow"),
        ).toBe("37");
        expect(
            wrapper
                .find('[data-upload-name="blue.png"] [role="progressbar"]')
                .attributes("aria-valuenow"),
        ).toBe("81");
        requests[0].onUploadProgress({
            loaded: 100,
            total: 100,
            percentage: 100,
        });
        await flushPromises();
        expect(red.text()).toContain("Guardando");
        expect(red.find("img").attributes("src")).toBe("blob:red.png");
        expect(red.attributes("data-photo-id")).toBeUndefined();
        expect(
            wrapper
                .find('[aria-label="Galería de galletas"]')
                .attributes("aria-busy"),
        ).toBe("true");
        // A live reload can beat both upload responses, including an event from another tab.
        await wrapper.setProps({ photos: [photo(21), photo(20), photo(19), old] });
        expect(wrapper.findAll(".photo")).toHaveLength(4);
        expect(wrapper.find(".count").text()).toBe("1");
        saved(requests[1], photo(20)); // Blue finishes before red.
        await flushPromises();
        await wrapper.setProps({ photos: [photo(21), photo(20), photo(19), old] });
        expect(wrapper.findAll('[data-photo-id="20"]')).toHaveLength(1);
        expect(names(wrapper)).toEqual(["red.png", "blue.png", "green.png"]);
        expect(requests.every((request) => !request.signal.aborted)).toBe(true);
        failed(requests[2], 422, { photo: ["El contenido no es una imagen."] });
        saved(requests[0], photo(21));
        await flushPromises();
        wrapper.findAll(".upload-card").forEach((card, index) => {
            expect(card.element).toBe(original[index]);
        });
        expect(red.find("img").attributes()).toMatchObject({
            src: "/photos/21",
            width: "400",
            height: "700",
        });
        expect(wrapper.find('[role="alert"]').text()).toContain(
            "El contenido no es una imagen",
        );
        expect(
            wrapper
                .findAll("[data-photo-id]")
                .map((card) => card.attributes("data-photo-id")),
        ).toEqual(["21", "20", "19", "3"]);
        expect(
            wrapper
                .find('[aria-label="Galería de galletas"]')
                .attributes("aria-busy"),
        ).toBe("false");
        await drop(wrapper, [file("yellow.png"), file("pink.png")]);
        expect(names(wrapper)).toEqual([
            "yellow.png",
            "pink.png",
            "red.png",
            "blue.png",
            "green.png",
        ]);
        saved(requests[4], photo(22));
        saved(requests[3], photo(23));
        await flushPromises();
        await wrapper.setProps({
            photos: [photo(23), photo(22), photo(21), photo(20), photo(19), old],
        });
        expect(names(wrapper)).toEqual([
            "yellow.png",
            "pink.png",
            "red.png",
            "blue.png",
            "green.png",
        ]);
        expect(wrapper.findAll(".photo")).toHaveLength(7);
        await wrapper.find(".failed button").trigger("click");
        expect(wrapper.findAll(".photo")).toHaveLength(6);
    });

    it("shows drop feedback and independent session errors without discarding other files", async () => {
        const wrapper = render();
        expect(wrapper.text()).toContain("Tu primera galleta va aquí.");
        await wrapper.find("main").trigger("dragenter");
        expect(wrapper.find(".drop-overlay").exists()).toBe(true);
        await drop(wrapper, [file("cookie.png")]);
        expect(wrapper.find(".drop-overlay").exists()).toBe(false);
        failed(requests[0], 419);
        await flushPromises();
        expect(wrapper.find('[role="alert"]').text()).toContain(
            "Tu sesión terminó",
        );
        await wrapper.find(".upload-state button").trigger("click");
        expect(wrapper.find(".empty-state").exists()).toBe(true);
    });

    it("orders mixed Rust and Go photos by nanosecond timestamp then ID", () => {
        const wrapper = render([
            { ...photo(7), created_at: "2026-01-02T12:00:00.123456789+00:00" },
            { ...photo(2), created_at: "2026-01-02T12:00:00.123456790+00:00" },
            { ...photo(4), created_at: "2026-01-02T12:00:00.123456790+00:00" },
        ]);
        expect(
            wrapper
                .findAll("[data-photo-id]")
                .map((node) => node.attributes("data-photo-id")),
        ).toEqual(["4", "2", "7"]);
    });

    it("rejects unsupported files without sending", async () => {
        const wrapper = render();
        await drop(wrapper, [
            new File(["svg"], "unsafe.svg", { type: "image/svg+xml" }),
        ]);
        expect(requests).toHaveLength(0);
        expect(wrapper.find('[role="alert"]').text()).toContain("hasta 10 MB");
    });
});
