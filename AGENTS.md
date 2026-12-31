# Cookie Jar · guía para agentes

- La aplicación usa Laravel Go, Inertia/Vue, SQLite y fotos privadas en disco local. En la VM, la raíz de la aplicación es `/srv/cookie-jar/current`.
- Antes de administrar la VM, configuración, servicio, compilación, migraciones o backups, lee y sigue [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).
- Consulta [docs/VERIFICATION.md](docs/VERIFICATION.md) para conocer las pruebas realizadas, el despliegue y los límites pendientes. No confundas las pruebas con fixtures con una restauración real de Snapshooter.

## Laravel Go

- `main.go` incorpora la vista y el renderer Vue. `internal/cookiejar/` contiene configuración, rutas, handlers y comandos; `internal/realtime/` usa Sockudo y `internal/ssr/` usa V8.
- Consulta `$(go env GOPATH)/pkg/mod/go.laravel.com@v0.7.0/docs`. Usa `go:migrate` y `go:migrate:status` para no modificar el registro histórico de Rust.
- Ejecuta `npm ci && npm run build` antes de Go. Usa `export CC=clang-21 CXX=clang++-21 CGO_CXXFLAGS='-O2 -g0 -nostdinc++' CGO_ENABLED=1`, `go test -trimpath ./...`, `go vet -trimpath ./...` y `gofmt`. No ejecutes compilaciones Go simultáneas en orbs pequeños.
- `bash scripts/package.sh` compila la entrega y `bash scripts/smoke-release.sh` la prueba con SQLite temporal.

## Implementación Rust de respaldo

Las instrucciones de Rust y sus skills solo aplican al trabajar en el respaldo. La aplicación Go comparte el frontend Vue y las pruebas operativas.

- `src/lib.rs`: configuración de `Application`, migraciones, autenticación, routing y middleware.
- `src/http/mod.rs`: rutas y `HandleInertiaRequests`; `src/http/auth.rs` y `src/http/photos.rs`: handlers por recurso.
- `src/ssr.rs` y `resources/js/ssr.js`: gateway V8 y renderer Vue embebido en el ejecutable, sin servidor Node.
- `src/models/`: modelos y factories.
- `src/config.rs`: configuración de la aplicación.
- `src/console.rs`: comandos de consola.
- `src/testing.rs`: configuración aislada de las pruebas Rust.
- `database/migrations/`: migraciones Rust compiladas en el binario.
- `resources/js/app.js`, `resources/js/pages/*.vue` y `resources/js/components/`: frontend Inertia/Vue en JavaScript, no React/TypeScript.
- `resources/css/app.css` y `resources/views/app.html`: Tailwind y vista raíz.
- `tests/flows.rs`, `tests/ssr.rs`, `tests/frontend/` y `tests/test_*.py`: pruebas HTTP, SSR/hidratación, Vue y herramientas operativas.

## Comandos

- Pruebas Rust: `cargo test --locked` (puede filtrarse por nombre).
- Comandos de aplicación: `cargo run --locked -- <comando>`, por ejemplo `route:list`.
- Clippy: `cargo clippy --locked --all-targets -- -D warnings`.
- Formato: `cargo fmt --all -- --check`; aplicar formato con `cargo fmt --all`.
- Compilar ejecutable: `cargo build --locked`.
- Instalar dependencias frontend: `npm ci`.
- Pruebas Vue: `LARAVEL_BYPASS_ENV_CHECK=1 npm test` (el bypass es solo para Vitest, que no abre un servidor HMR).
- Compilar assets y renderer SSR: `npm run build`, antes de compilar/probar Rust o ejecutar las pruebas Vue. Recompila Rust después de cambiar el renderer: el bundle queda embebido, no se lee en runtime.
- Pruebas operativas aisladas: `python3 -m unittest discover -s tests -p 'test_*.py' -v`.
- El toolchain está fijado en `rust-toolchain.toml`; CI usa Node 24. No existen los scripts `types:check`, `check` ni `check:fix` del starter React.

## Convenciones

- Consulta primero la documentación del framework instalado mediante `writing-laravel-rust-apps`. No deduzcas APIs Rust a partir de Laravel PHP u otros frameworks.
- Los skills conservan ejemplos del starter upstream; para rutas de archivos y comandos de Cookie Jar usa el mapa anterior, sin reorganizar la aplicación para imitar el starter.
- Sigue los patrones de los archivos vecinos. Organiza por dominio y mantén juntos el modelo, su factory y su policy cuando existan; no crees un archivo por tipo ni capas especulativas de repositorios o wrappers.
- Mantén handlers pequeños y orientados a recursos con `index`, `show`, `create`, `store`, `edit`, `update`, `destroy`. Para operaciones distintas, usa un subrecurso enfocado en vez de verbos personalizados dentro del mismo recurso.
- Usa nombres de dominio, funciones cohesivas y control de flujo directo. Comenta solo el motivo no evidente, no lo que ya explica el código.
- Prueba comportamiento observable mediante HTTP y fakes de subsistemas. Prueba directamente la lógica de jobs, listeners o tareas si se añaden; no pruebes internals del framework ni el scheduler en sí.
- El frontend usa `@inertiajs/vue3`, Vue SFC y Vite, con SSR en V8 embebido y sin Vite Plus. Para HMR desactiva SSR con `INERTIA_SSR=false` y reinicia Rust. Conserva las APIs y patrones Vue existentes; el skill React `inertia-frontend` del starter no se importa.

## Skills

Carga el skill relevante de `.agents/skills/`:

- `writing-laravel-rust-apps`: documentación de la versión instalada, estructura, handlers, acciones y estilo Rust.
- `database-and-models`: modelos, queries tipadas, relaciones, migraciones forward-only y factories.
- `validation-and-input`: cuerpos tipados, queries, autorización y reglas de validación.
- `auth-and-authorization`: sesiones, login/logout, policies y permisos.
- `queues-and-workflows`: jobs, workflows, eventos, listeners y tareas programadas, si se añaden.
- `testing-laravel-rust-apps`: pruebas HTTP y de componentes backend con bases aisladas y fakes.
- `upgrading-laravel-rust`: actualizaciones del framework y cambios de su `docs/upgrade.md`.
