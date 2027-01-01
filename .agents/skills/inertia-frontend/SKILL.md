---
name: inertia-frontend
description: Builds Inertia v3 and Vue pages, forms and live props in Cookie Jar. Use when editing resources/js, styles, Go views, Inertia responses or embedded SSR.
---

# Inertia con Laravel Go y Vue

Consulta `inertia.md` en la ruta que devuelve `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`. Para el cliente usa la API de `@inertiajs/vue3` instalada y los componentes vecinos.

- `inertia.Render("Dashboard", ...)` resuelve `resources/js/pages/Dashboard.vue`. Usa componentes Vue SFC en JavaScript y comparte las opciones de `resources/js/inertia.js` entre `app.js` y `ssr.js`.
- Conserva las props y los indicadores de historial en la primera visita HTML y las visitas JSON. El renderer V8 recibe el JSON de Inertia desde `internal/cookiejar/app.go`. Mantén las APIs del navegador fuera del render inicial.
- Para cambios en props privadas o en vivo, prueba la autorización del canal y la reconciliación tras reconectar. Para cambios en SSR, cubre también la caída a CSR con `resources/go-views/app.html`.
- Compila con `npm run build` antes de ejecutar `LARAVEL_BYPASS_ENV_CHECK=1 npm test` y recompila Go para incorporar el renderer. Para HMR usa `INERTIA_SSR=false` y reinicia la aplicación.
