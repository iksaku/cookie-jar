<script setup>
import { Head, Link } from "@inertiajs/vue3";
defineProps({ error: Object });
</script>
<template>
    <Head title="Algo salió mal" />
    <main class="auth-wrap">
        <section class="auth-card">
            <p class="eyebrow">COOKIE JAR · {{ error?.status }}</p>
            <h1>No pudimos abrir esta página.</h1>
            <p>{{ error?.message }}</p>
            <Link href="/dashboard">Volver a la galería →</Link>
        </section>
    </main>
</template>
