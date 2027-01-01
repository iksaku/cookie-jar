# Cookie Jar · guía para agentes

Cookie Jar usa Laravel Go, Inertia/Vue, SQLite y fotos privadas en disco local. En la VM, la raíz es `/srv/cookie-jar/current`. Antes de administrar la VM, configuración, servicio, compilación, migraciones o backups, lee [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md). Consulta [docs/VERIFICATION.md](docs/VERIFICATION.md) para distinguir las pruebas con fixtures de una restauración real de Snapshooter.

## Laravel Go

- `main.go` incorpora las vistas de `resources/go-views/` y el renderer Vue. `internal/cookiejar/` contiene configuración, rutas, handlers y comandos. `internal/realtime/` usa Sockudo y `internal/ssr/` usa V8. Mantén estos límites en lugar de copiar los directorios del starter.
- Usa `go:migrate` y `go:migrate:status` para conservar el registro histórico de Rust. `src/` y `database/migrations/*.rs` son el respaldo, no el backend activo. Prueba con bases y discos temporales, nunca con datos compartidos.
- `resources/js/` usa Vue SFC, JavaScript y Vite. Los ejemplos de React, TypeScript y Vite Plus del starter no se aplican aquí.

## Verificación

- Ejecuta `npm ci && npm run build` antes de Go o Vitest. Recompila Go al cambiar el renderer embebido.
- Usa `export CC=clang-21 CXX=clang++-21 CGO_CXXFLAGS='-O2 -g0 -nostdinc++' CGO_ENABLED=1`, `go test -mod=readonly -trimpath -vet=all -count=1 ./...`, `go vet -trimpath ./...` y `gofmt`. No ejecutes compilaciones Go simultáneas en orbs pequeños.
- Ejecuta `LARAVEL_BYPASS_ENV_CHECK=1 npm test` para Vue y `python3 -m unittest discover -s tests -p 'test_*.py' -v` para herramientas operativas.
- `bash scripts/package.sh` compila la entrega y `bash scripts/smoke-release.sh` la prueba con SQLite temporal.

## Skills

Carga el skill correspondiente de `.agents/skills/` antes de trabajar. Usa la documentación de la versión instalada, no deduzcas APIs a partir de Laravel PHP.

- `writing-laravel-go-apps`: documentación, estructura, handlers por recurso y acciones.
- `database-and-models`: modelos, consultas, migraciones y factories.
- `validation-and-input`: formularios, parámetros de consulta y subidas.
- `auth-and-authorization`: sesiones, login, permisos y políticas.
- `testing-laravel-go-apps`: pruebas HTTP, comandos, bases aisladas y fakes.
- `inertia-frontend`: Inertia, Vue, SSR e hidratación.
- `queues-and-workflows`: jobs, eventos, listeners y tareas programadas.
- `ai-sdk`: agentes, herramientas, embeddings y pruebas de IA.
- `upgrading-laravel-go`: actualizaciones del framework y guía de migración.
