<script setup>
import { Head, useForm } from "@inertiajs/vue3";
const form = useForm({ email: "", password: "" });
const submit = () =>
    form.post("/login", { onFinish: () => form.reset("password") });
</script>

<template>
    <Head title="Iniciar sesión" />
    <main class="auth-wrap">
        <div
            class="grid w-full max-w-lg overflow-hidden rounded-3xl border border-[#dfd8cb] bg-[#fffdf9] shadow-[0_20px_80px_-40px_#79694d50] lg:max-w-5xl lg:grid-cols-2"
        >
            <aside
                class="auth-story relative hidden flex-col justify-between overflow-hidden bg-[#e7eadf] p-12 lg:flex"
                aria-hidden="true"
            >
                <p
                    class="text-[10px] font-semibold tracking-[.2em] text-[#52604c]"
                >
                    PEQUEÑOS MOMENTOS, BIEN GUARDADOS.
                </p>
                <div class="cookie-illustration">
                    <span></span><span></span><i>recién<br />horneadas</i>
                </div>
                <div class="relative">
                    <h2 class="mb-4 text-[38px] leading-tight text-[#3d4939]">
                        La vida sabe mejor<br />con una galleta.
                    </h2>
                    <p class="max-w-72 text-sm leading-relaxed text-[#59624f]">
                        Un pequeño frasco para esas recetas, tardes y recuerdos
                        que quieres conservar.
                    </p>
                </div>
            </aside>
            <section class="auth-card">
                <div class="brand">
                    <span class="cookie-mark">●</span> cookie jar<span
                        class="brand-dot"
                        >.</span
                    >
                </div>
                <p class="eyebrow">TU PEQUEÑA COLECCIÓN</p>
                <h1>Qué gusto verte.</h1>
                <p class="muted">Tus mejores galletas, en un solo lugar.</p>
                <form @submit.prevent="submit">
                    <label for="email">Correo electrónico</label>
                    <input
                        id="email"
                        v-model="form.email"
                        type="email"
                        autocomplete="username"
                        required
                        maxlength="255"
                    />
                    <p v-if="form.errors.email" class="error" role="alert">
                        {{ form.errors.email }}
                    </p>
                    <label for="password">Contraseña</label>
                    <input
                        id="password"
                        v-model="form.password"
                        type="password"
                        autocomplete="current-password"
                        required
                    />
                    <p v-if="form.errors.password" class="error" role="alert">
                        {{ form.errors.password }}
                    </p>
                    <button class="primary" :disabled="form.processing">
                        {{
                            form.processing
                                ? "Entrando…"
                                : "Entrar a mi galería →"
                        }}
                    </button>
                </form>
                <p class="auth-link">
                    Una colección privada, hecha con cariño.
                </p>
            </section>
        </div>
        <p class="auth-foot">Hecho para guardar cosas buenas.</p>
    </main>
</template>
