<script setup>
import { onBeforeUnmount, onMounted, ref } from "vue";
import { useHttp } from "@inertiajs/vue3";
import { isSessionExpired } from "../session.js";
import DeletePhoto from "./DeletePhoto.vue";

const props = defineProps({ upload: Object });
const emit = defineEmits(["saved", "settled", "dismiss", "deleted"]);
// One Inertia HTTP form per file: no router visits, shared cancellation, or stale page responses.
const form = useHttp({ photo: props.upload.file });
const preview = URL.createObjectURL(props.upload.file);
const dimensions = ref(null);
const previewFailed = ref(false);
const progress = ref(0);
const status = ref("uploading");
const error = ref("");

function loaded(event) {
    if (!dimensions.value && event.target.naturalWidth) {
        dimensions.value = {
            width: event.target.naturalWidth,
            height: event.target.naturalHeight,
        };
    }
    if (status.value === "done") URL.revokeObjectURL(preview);
}

onMounted(async () => {
    if (
        !["image/jpeg", "image/png", "image/webp", "image/gif"].includes(
            form.photo.type,
        ) ||
        form.photo.size > 10 * 1024 * 1024
    ) {
        error.value = "Usa JPG, PNG, WebP o GIF de hasta 10 MB.";
        status.value = "error";
        emit("settled");
        return;
    }
    try {
        await form.post("/photos", {
            onProgress(event) {
                progress.value = event.percentage ?? 0;
                if (event.total > 0 && event.loaded >= event.total)
                    status.value = "saving";
            },
            onSuccess(photo) {
                status.value = "done";
                emit("saved", photo);
            },
            onError(errors) {
                status.value = "error";
                error.value = errors.photo || "No se pudo guardar esta foto.";
            },
        });
    } catch (failure) {
        status.value = "error";
        error.value = isSessionExpired(failure.response)
            ? "Tu sesión terminó. Recarga e inicia sesión para subir la foto."
            : "No se pudo subir. Revisa tu conexión y vuelve a seleccionarla.";
    } finally {
        emit("settled");
    }
});
onBeforeUnmount(() => {
    form.cancel();
    URL.revokeObjectURL(preview);
});
</script>

<template>
    <article
        class="photo upload-card"
        :class="{ 'has-dimensions': dimensions, failed: status === 'error' }"
        :data-photo-id="upload.photo?.id"
        :data-upload-name="upload.file.name"
        :data-upload-state="status"
    >
        <img
            :src="upload.photo?.url || preview"
            :alt="upload.file.name"
            :class="{ invisible: previewFailed }"
            :width="dimensions?.width"
            :height="dimensions?.height"
            @load="loaded"
            @error="previewFailed = true"
        />
        <div v-if="status !== 'done'" class="upload-state" role="status">
            <template v-if="status === 'error'">
                <span
                    class="grid size-11 place-items-center rounded-full bg-white/15 text-2xl"
                    aria-hidden="true"
                    >!</span
                >
                <small class="max-w-full truncate">{{ upload.file.name }}</small>
                <p role="alert">{{ error }}</p>
                <button @click="emit('dismiss')">Quitar</button>
            </template>
            <template v-else-if="status === 'saving'">
                <span class="saving-icon" aria-hidden="true">✓</span>
                <span>Guardando</span>
                <small>Un recuerdo a buen recaudo…</small>
            </template>
            <template v-else>
                <div
                    class="progress-ring"
                    role="progressbar"
                    :aria-label="`Subiendo ${upload.file.name}`"
                    :aria-valuenow="progress"
                    aria-valuemin="0"
                    aria-valuemax="100"
                >
                    <svg viewBox="0 0 64 64" aria-hidden="true">
                        <circle class="ring-track" cx="32" cy="32" r="27" />
                        <circle
                            class="ring-value"
                            cx="32"
                            cy="32"
                            r="27"
                            pathLength="100"
                            :stroke-dasharray="`${progress} 100`"
                        />
                    </svg>
                    <span>{{ progress }}<small>%</small></span>
                </div>
                <span>Subiendo tu galleta</span>
            </template>
        </div>
        <div v-else class="photo-caption">
            <span>Recién guardada</span><span aria-hidden="true">✓</span>
        </div>
        <DeletePhoto v-if="upload.photo" :photo="upload.photo" @deleted="emit('deleted', $event)" />
    </article>
</template>
