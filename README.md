# Cookie Jar · Laravel Rust

Demo privado para una presentación de recuperación con Snapshooter. Laravel Rust **0.2.0 beta**, Inertia 3, Vue 3 y Tailwind CSS 4; SQLite y fotos privadas en disco local. Sin PHP, Jetstream, registro público, PostgreSQL, S3, Redis ni workers adicionales.

## Desarrollo

Requiere Rust 1.99+ (probado con 1.100.1), compilador C/linker, Node 22.18+/24.11+/26 y npm. Desde la raíz:

```sh
cp .env.example .env
mkdir -p storage/app/private
npm ci
npm run build
cargo run -- key:generate
cargo run -- migrate
read -rs -p 'Contraseña de demo: ' DEMO_PASSWORD; echo
export DEMO_PASSWORD
cargo run -- demo:user
unset DEMO_PASSWORD
cargo run
```

`demo:user` crea `yo@jorgeglz.io`; si existe, no cambia su contraseña. La contraseña acordada se conserva en 1Password, nunca en este repositorio. Abre el puerto 8000 **solo en tu máquina de desarrollo**. Para HMR ejecuta `npm run dev` en otra terminal; no uses el archivo `public/hot` en producción.

### SSR embebido

`INERTIA_SSR=true` renderiza Login, Dashboard y Error en **V8 dentro del proceso Rust**.
El navegador hidrata esos nodos; las visitas Inertia siguen recibiendo JSON y las
subidas/descargas no pasan por V8. No hay servidor Node ni un puerto SSR.
`npm run build` genera los assets del navegador y `bootstrap/ssr/renderer.js`;
**ejecútalo antes de compilar o probar Rust**. `include_str!` incorpora el renderer en el
binario y Cargo lo recompila al cambiar el bundle. No se distribuye ese JS por separado.
Node/npm solo se necesitan al compilar; el primer build de V8 descarga su biblioteca
estática precompilada desde GitHub (requiere red y más caché/tiempo de compilación).

Después de cambiar Vue/JS, recompila ambos bundles y Rust para mantenerlos sincronizados.
Para HMR usa `INERTIA_SSR=false` y reinicia Rust: el renderer embebido no se actualiza
desde Vite. El mismo ajuste desactiva SSR sin recompilar para volver a CSR.

Un único hilo renderiza con un isolate nuevo por página para no compartir props privadas.
La cola admite ocho trabajos y la espera máxima es de dos segundos; error, saturación o
timeout devuelven el documento CSR. V8 no proporciona Node, `fetch`, timers ni un event
loop de I/O; los datos deben llegar en los props desde Rust. Solo se ejecuta el bundle
de confianza compilado con la app. No hay aislamiento de proceso ni recuperación ante
un fallo nativo/OOM de V8; no es un sandbox para código de usuarios ni un servicio SSR
general. Se conserva la prioridad del título gestionado por Laravel sobre `<Head>` Vue.

Después de iniciar sesión se abre `/dashboard`: selector múltiple «Subir galletas», drag-and-drop y galería masonry. Formatos JPG, PNG, GIF y WebP, hasta 10 MiB por archivo. Cada foto tiene una instancia independiente de **Inertia `useHttp`** y su propia petición: círculo con progreso real de transporte 0–100 %, estado «Guardando» al terminar el envío y foto persistida solo tras confirmar archivo + registro. Sin WebSockets, polling ni visitas de router que cancelen otra subida.

Los lotes nuevos aparecen antes que los anteriores. Durante la sesión, las tarjetas conservan identidad y orden de selección aunque terminen fuera de orden; éxito/error se resuelven por archivo, los errores se pueden quitar y los resultados no se duplican al actualizar props. Se conservan las dimensiones del preview al sustituirlo. **Tras recargar**, el servidor ordena por fecha e ID de guardado descendentes; el orden de selección no se persiste en el esquema. Esto prioriza estabilidad durante la subida sin añadir columnas de orden.

El servidor valida contenido y genera nombres aleatorios. SQLite guarda los registros; las fotos están en `storage/app/private/jars/cookies/<user-id>/`. `/photos/<id>` autentica y comprueba el propietario antes de servir bytes, con `Cache-Control: private, no-store`. No hay `storage:link` ni servidor público de fotos.

Cada foto guardada ofrece una X en la esquina superior derecha para eliminarla, con confirmación y opción de cancelar. En escritorio aparece al pasar el puntero por la foto o al enfocar sus controles con el teclado; en pantallas estrechas o sin hover permanece visible. `DELETE /photos/<id>` exige sesión, protección CSRF y propiedad; elimina solo esa fila y su archivo en el disco registrado, incluido el `public` histórico. Las rutas inseguras o compartidas requieren revisión y no se borran. Los errores conservan la tarjeta para reintentar; el éxito actualiza el contador y las otras pestañas mediante el canal privado existente. Si Sockudo falla, el borrado HTTP sigue funcionando y las otras pestañas se reconcilian al reconectar.

## Verificación

```sh
npm run build
cargo test --locked
cargo clippy --all-targets -- -D warnings
LARAVEL_BYPASS_ENV_CHECK=1 npm test
python3 -m unittest discover -s tests -p 'test_*.py' -v
```

Los tests Rust usan SQLite en memoria con migraciones y almacenamiento fake, sin requerir `.env`; las pruebas Python solo usan directorios temporales. La prueba de limpieza manual requiere Bash, `readlink` y la utilidad `sqlite3`; sustituye únicamente systemd, sin actuar sobre el servicio real. Ninguno ejecuta respaldos ni restauraciones en un servidor real.

GitHub Actions ejecuta estas comprobaciones, `cargo fmt --all -- --check` y `cargo build --locked`
en pushes a cualquier rama y en PR (incluidos los de forks). Se omite CI si solo cambian
archivos Markdown, `.gitignore`, `.editorconfig`, `.env.example` o archivos de `.agents/`
y `.amp/`. CI usa Ubuntu 24.04, el Rust
fijado en `rust-toolchain.toml` y Node 24 LTS, con dependencias de los lockfiles. No necesita
secretos ni acceso a la VM. Todo está en `.github/workflows/ci.yml`: si CI se activa en un push a
`main`, solo si pasa el job `checks`, compila/empaqueta en Debian 13 amd64 y despliega automáticamente,
sin variable de activación ni aprobación por ejecución. PR, forks y otras ramas
nunca empaquetan ni despliegan. Antes de incorporar el
workflow, configurar [GitHub OIDC, Tailscale y la VM](docs/AUTO_DEPLOY.md).

## Actualizaciones de Laravel Rust

La referencia oficial para futuras actualizaciones es el skill
[upgrading-laravel-rust](https://github.com/laravel/rust/blob/0.x/.agents/skills/upgrading-laravel-rust/SKILL.md)
del starter de Laravel ([revisión consultada](https://github.com/laravel/rust/blob/46f28287150d7de2e8f39238d78473f697d6ed86/.agents/skills/upgrading-laravel-rust/SKILL.md)).
Está incluido en [`.agents/skills/upgrading-laravel-rust/SKILL.md`](.agents/skills/upgrading-laravel-rust/SKILL.md),
sin modificaciones, junto a los otros seis skills de backend/framework de esa revisión.
Se conserva la estructura upstream: el script compartido `docs-path.sh` está en
`.agents/skills/writing-laravel-rust-apps/scripts/`, no dentro del skill de actualización.
El [AGENTS.md upstream](https://github.com/laravel/rust/blob/46f28287150d7de2e8f39238d78473f697d6ed86/AGENTS.md)
se incorporó adaptando rutas y comandos a Cookie Jar y conservando las instrucciones de
operación. No se importa `inertia-frontend`: corresponde a React/TypeScript/Vite Plus,
mientras esta aplicación usa Vue/JavaScript/Vite; `AGENTS.md` documenta esa diferencia.
La guía de cambios de cada versión está incluida en el crate resuelto,
en `laravel-rust-<versión>/docs/upgrade.md` dentro del registro de Cargo
([guía de 0.2.0](https://github.com/laravel/rust-framework/blob/v0.2.0/docs/upgrade.md)),
no solo en el `UPGRADE.md` de su raíz. Las comprobaciones de CI de este proyecto siguen
siendo la referencia para validar Cookie Jar; actualizar código no despliega la VM.

## Distribución y operación

- [Despliegue manual Debian 13 amd64, systemd, Caddy, respaldo y Tailscale](docs/DEPLOYMENT.md).
- `bash scripts/package.sh` genera `target/cookie-jar-linux-amd64.tar.gz`. El paquete contiene binario, assets, vista raíz, comando manual de limpieza y documentación operativa; **no incorpora configuración ni datos**.
- [Resultados de verificación, compatibilidad y caché de compilación](docs/VERIFICATION.md).

## Limpieza manual de la colección

Para una limpieza manual de la colección, el operador puede ejecutar en la VM `sudo cookie-jar-clean-slate` (`/usr/local/bin/cookie-jar-clean-slate`, enlace a `current/bin/cookie-jar-clean-slate`). Es un comando **destructivo, sin confirmación**. Detiene brevemente la app, vacía `jar_images` y `jars`, elimina todos los uploads bajo `storage/app/private/jars/cookies` y vuelve a arrancar el servicio. No filtra por propietario ni comprueba relaciones, manifiestos o backups. Puede ejecutarse repetidamente aunque la galería ya esté vacía.

Conserva el archivo SQLite, las tablas de usuarios/sesiones/migraciones, contraseña, configuración, binario y respaldos. No reinicia la numeración de IDs. Recarga el dashboard después de ejecutarlo. Se instala siguiendo [DEPLOYMENT.md](docs/DEPLOYMENT.md); crear o instalar el comando no lo ejecuta ni programa limpiezas automáticas.

## Esquema anterior

Las migraciones Rust conservan los nombres históricos de creación de `users`, `jars` y `jar_images`; agregan `user_id` nullable, `disk` y un índice de orden. Las fotos nuevas siempre reciben propietario. Las antiguas eran compartidas y permanecen sin dueño, invisibles hasta asignarlas explícitamente tras revisar su procedencia. `rust_sessions` evita reutilizar payloads PHP incompatibles.

Esta entrega crea una SQLite nueva; no convierte automáticamente una base PostgreSQL/MySQL anterior. Si se necesita importar datos, hazlo primero sobre una copia: conserva IDs, hashes Bcrypt, fechas y rutas; ajusta las secuencias/IDs y el registro `migrations` según los archivos de origen. Verifica cada referencia a archivo. El código no utiliza las antiguas columnas de Jetstream ni ofrece 2FA, API tokens o perfiles. No apuntes al origen PHP esperando una conversión automática.

## Amp orbs

`.agents/setup` instala los paquetes de compilación/pruebas que falten, Rust **1.100.1**
con Clippy/rustfmt y, solo si Node no es compatible, Node **24.11.0** con checksum oficial.
Descarga las dependencias de ambos lockfiles y compila los assets. No compila todo Rust:
`cargo test --locked` o `cargo build --locked` reutilizan el registro descargado y cualquier
caché existente en `~/.cargo/build/laravel-rust`. No se necesita PHP, Composer, Redis,
PostgreSQL, Docker ni acceso a la VM para preparar este checkout.

Setup también instala `tailscale` y `tailscaled` sin iniciar el servicio ni conectar el orb
a la red privada. La autenticación se realiza solo cuando se necesita
[administrar la VM](docs/DEPLOYMENT.md#11-administración-por-tailscale).

Amp guarda el resultado de setup en su snapshot del proyecto. Un snapshot exacto omite
setup; uno desactualizado vuelve a ejecutarlo sobre las herramientas/cachés conservadas.
Los hooks deben llegar a la rama base del proyecto para preparar futuros orbs; un commit
local o una ejecución manual no publica ni comprueba ese snapshot.

`.agents/resume` se ejecuta después de activar/restaurar el orb y en cada despertar:
crea `.env` desde el ejemplo **solo si falta**, con permisos privados, y las carpetas locales
de almacenamiento. No descarga, migra, crea usuarios, genera claves ni arranca servicios.
Completa una vez los pasos `key:generate`, `migrate` y `demo:user` de Desarrollo usando
credenciales propias del orb, nunca las del demo desplegado. Configuración, SQLite y fotos
existentes no se sustituyen al repetir los hooks. Setup no escribe claves ni sesiones que
puedan quedar compartidas en un snapshot.

Para comprobarlos localmente, ejecuta `.agents/setup` dos veces y `.agents/resume` dos veces.
Esto comprueba repetición e inicialización, **no** una restauración real de snapshot ni un
ciclo real de pausa/despertar de Amp. Consulta los logs de hooks en
`~/.cache/amp/logs/setup.log` y `resume.log`. Los orbs de Amp son independientes de los
respaldos de Snapshooter y estos hooks no administran el demo en producción.
