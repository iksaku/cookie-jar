<script setup>
import { ref } from "vue";
import { useHttp } from "@inertiajs/vue3";
import { isSessionExpired } from "../session.js";

const props = defineProps({ photo: Object });
const emit = defineEmits(["deleted"]);
const dialog = ref(null);
const error = ref("");
const form = useHttp({});

async function destroy() {
    error.value = "";
    try {
        await form.delete(`/photos/${props.photo.id}`, {
            onError() {
                error.value = "No se pudo eliminar esta foto. Vuelve a intentarlo.";
            },
        });
        if (error.value) return;
    } catch (failure) {
        const status = failure.response?.status;
        if (status !== 404) {
            error.value = isSessionExpired(failure.response)
                ? "Tu sesión terminó. Recarga e inicia sesión para eliminar la foto."
                : status === 409
                  ? "Esta foto necesita revisión antes de eliminarse. No se ha borrado."
                  : "No se pudo confirmar la eliminación. Revisa tu conexión y vuelve a intentarlo.";
            return;
        }
    }
    dialog.value?.close();
    emit("deleted", props.photo.id);
}
</script>

<template>
    <button
        class="delete-photo"
        :aria-label="`Eliminar foto ${photo.id}`"
        @click="error = ''; dialog.showModal()"
    >
        <svg
            width="20"
            height="20"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            aria-hidden="true"
        >
            <path d="M4 4l16 16M20 4 4 20" />
        </svg>
    </button>
    <dialog
        ref="dialog"
        class="delete-dialog"
        :aria-labelledby="`delete-title-${photo.id}`"
        @cancel="form.processing && $event.preventDefault()"
    >
        <h2 :id="`delete-title-${photo.id}`">¿Eliminar esta foto?</h2>
        <p>La foto se quitará de tu colección. Esta acción no se puede deshacer.</p>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <div class="delete-actions">
            <button autofocus class="text-button" :disabled="form.processing" @click="dialog.close()">
                Cancelar
            </button>
            <button class="primary" :disabled="form.processing" @click="destroy">
                {{ form.processing ? "Eliminando…" : "Eliminar foto" }}
            </button>
        </div>
    </dialog>
</template>
