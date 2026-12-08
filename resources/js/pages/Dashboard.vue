<script setup>
import { computed, inject, onMounted, onBeforeUnmount, ref, watch } from "vue";
import { Head, router } from "@inertiajs/vue3";
import UploadCard from "../components/UploadCard.vue";
import DeletePhoto from "../components/DeletePhoto.vue";

const props = defineProps({
    photos: { type: Array, default: () => [] },
    name: String,
    photoChannel: String,
});
const echo = inject("echo", null);
const picker = ref(null);
const uploads = ref([]);
const dragging = ref(0);
const busy = computed(() => uploads.value.some((upload) => upload.busy));
const visiblePhotos = ref(props.photos);
const deletedIds = new Set();
const notice = ref("");
// Defer incoming lists until every local response is known, including other tabs' events.
watch([() => props.photos, busy], ([photos, pending]) => {
    if (!pending) visiblePhotos.value = photos.filter((photo) => !deletedIds.has(photo.id));
});
watch(() => props.photos, (photos) => {
    if (busy.value) return;
    const ids = new Set(photos.map((photo) => photo.id));
    uploads.value = uploads.value.filter((upload) => !upload.photo || ids.has(upload.photo.id));
});
watch(busy, (pending) => {
    if (!pending) router.reload({ only: ["photos"] });
});

function deleted(id) {
    deletedIds.add(id);
    visiblePhotos.value = visiblePhotos.value.filter((photo) => photo.id !== id);
    uploads.value = uploads.value.filter((upload) => upload.photo?.id !== id);
    notice.value = "Foto eliminada de tu colección.";
}
const ordered = computed(() => {
    const uploaded = new Set(uploads.value.map((upload) => upload.photo?.id));
    return visiblePhotos.value
        .filter((photo) => !uploaded.has(photo.id))
        .toSorted(
            (a, b) => b.created_at.localeCompare(a.created_at) || b.id - a.id,
        );
});
const count = computed(
    () =>
        ordered.value.length +
        uploads.value.filter((upload) => upload.photo).length,
);

function loggedOut(event) {
    if (event.key !== "cookie-jar:logout") return;
    if (echo) echo().disconnect();
    window.location.assign("/login");
}

function logout() {
    router.post("/logout", {}, {
        onSuccess() {
            localStorage.setItem("cookie-jar:logout", crypto.randomUUID());
        },
    });
}

onMounted(() => {
    window.addEventListener("storage", loggedOut);
    if (echo) {
        // Reconcile after authorization, including uploads missed before the first connection.
        echo().private(props.photoChannel).subscribed(() => {
            router.reload({ only: ["photos"] });
        });
        echo().connector.pusher.connect();
    }
});
onBeforeUnmount(() => {
    window.removeEventListener("storage", loggedOut);
    if (echo) echo().disconnect();
});

function uploadFiles(files) {
    const batch = Array.from(files).map((file) => ({
        id: crypto.randomUUID(),
        file,
        photo: null,
        busy: true,
    }));
    // New batches first; a card's client identity and position never depend on completion time.
    uploads.value.unshift(...batch);
    if (picker.value) picker.value.value = "";
}

function dismiss(upload) {
    uploads.value = uploads.value.filter((item) => item.id !== upload.id);
}
function drop(event) {
    dragging.value = 0;
    uploadFiles(event.dataTransfer.files);
}
</script>

<template>
    <Head title="Mis galletas" />
    <header class="topbar">
        <a class="brand" href="/dashboard"
            ><span class="cookie-mark">●</span> cookie jar<span
                class="brand-dot"
                >.</span
            ></a
        >
        <nav>
            <span class="greeting">Hola, {{ name }}</span
            ><button class="text-button" @click="logout">
                Cerrar sesión ↗
            </button>
        </nav>
    </header>
    <main
        class="dashboard"
        @dragenter.prevent="dragging++"
        @dragover.prevent
        @dragleave.prevent="dragging = Math.max(0, dragging - 1)"
        @drop.prevent="drop"
    >
        <section class="gallery-heading relative">
            <div>
                <p class="eyebrow flex items-center gap-2">
                    <span
                        class="inline-block size-1.5 rounded-full bg-[#6b7d58]"
                        aria-hidden="true"
                    ></span>
                    HORNEADAS PARA RECORDAR
                </p>
                <h1>Mis galletas<span class="brand-dot">.</span></h1>
                <p class="muted">Pequeñas obras maestras. Grandes recuerdos.</p>
            </div>
            <div class="flex flex-col items-start gap-3 md:items-end">
                <button
                    class="primary upload-button shadow-sm"
                    @click="picker.click()"
                >
                    <span aria-hidden="true">＋</span> Subir galletas
                </button>
                <span class="text-[10px] text-[#756b5c]"
                    >De tu horno a tu colección.</span
                >
            </div>
            <input
                ref="picker"
                class="file-picker"
                type="file"
                accept="image/jpeg,image/png,image/webp,image/gif"
                multiple
                aria-label="Seleccionar fotos de galletas"
                @change="uploadFiles($event.target.files)"
            />
        </section>
        <div class="gallery-meta">
            <span
                >MI COLECCIÓN <span class="count">{{ count }}</span></span
            ><span>Más recientes primero ↓</span>
        </div>
        <p v-if="notice" class="gallery-notice" role="status">{{ notice }}</p>
        <section
            class="gallery"
            :class="{ dragging }"
            aria-label="Galería de galletas"
            :aria-busy="uploads.some((item) => item.busy)"
        >
            <div v-if="dragging" class="drop-overlay">
                <div class="drop-message">
                    Suelta tus galletas aquí<br /><small
                        >Nosotros guardamos los recuerdos.</small
                    >
                </div>
            </div>
            <div v-if="!count && !uploads.length" class="empty-state">
                <span class="empty-cookie" aria-hidden="true">●</span>
                <h2>Tu primera galleta va aquí.</h2>
                <p>Arrastra tus fotos o usa «Subir galletas» para empezar.</p>
                <small>JPG, PNG, WebP y GIF · hasta 10 MB por foto</small>
            </div>
            <div v-else class="masonry">
                <UploadCard
                    v-for="upload in uploads"
                    :key="upload.id"
                    :upload="upload"
                    @saved="upload.photo = $event"
                    @settled="upload.busy = false"
                    @dismiss="dismiss(upload)"
                    @deleted="deleted"
                />
                <article
                    v-for="photo in ordered"
                    :key="photo.id"
                    class="photo"
                    :data-photo-id="photo.id"
                >
                    <img
                        :src="photo.url"
                        :alt="`Galleta de tu colección, foto ${photo.id}`"
                        loading="lazy"
                    />
                    <div class="photo-caption">
                        <span>Recién guardada</span
                        ><span aria-hidden="true">↗</span>
                    </div>
                    <DeletePhoto :photo="photo" @deleted="deleted" />
                </article>
            </div>
        </section>
        <footer class="gallery-footer">
            <span>Un frasco lleno de buenos momentos.</span
            ><span>Arrastra fotos para añadir más ↗</span>
        </footer>
    </main>
    <div class="sr-only" aria-live="polite">{{ count }} fotos guardadas.</div>
</template>
