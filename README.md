# Cookie Jar · Laravel Rust

Demo privado para una presentación de recuperación con Snapshooter. Laravel Rust **0.1.4 beta**, Inertia 3, Vue 3 y Tailwind CSS 4; SQLite y fotos privadas en disco local. Sin PHP, Jetstream, registro público, PostgreSQL, S3, Redis ni workers adicionales.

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

Después de iniciar sesión se abre `/dashboard`: selector múltiple «Subir galletas», drag-and-drop y galería masonry. Formatos JPG, PNG, GIF y WebP, hasta 10 MiB por archivo. Cada foto tiene una instancia independiente de **Inertia `useHttp`** y su propia petición: círculo con progreso real de transporte 0–100 %, estado «Guardando» al terminar el envío y foto persistida solo tras confirmar archivo + registro. Sin WebSockets, polling ni visitas de router que cancelen otra subida.

Los lotes nuevos aparecen antes que los anteriores. Durante la sesión, las tarjetas conservan identidad y orden de selección aunque terminen fuera de orden; éxito/error se resuelven por archivo, los errores se pueden quitar y los resultados no se duplican al actualizar props. Se conservan las dimensiones del preview al sustituirlo. **Tras recargar**, el servidor ordena por fecha e ID de guardado descendentes; el orden de selección no se persiste en el esquema. Esto prioriza estabilidad durante la subida sin añadir columnas de orden.

El servidor valida contenido y genera nombres aleatorios. SQLite guarda los registros; las fotos están en `storage/app/private/jars/cookies/<user-id>/`. `/photos/<id>` autentica y comprueba el propietario antes de servir bytes, con `Cache-Control: private, no-store`. No hay `storage:link` ni servidor público de fotos.

## Verificación

```sh
cargo test --locked
cargo clippy --all-targets -- -D warnings
npm test
npm run build
python3 -m unittest discover -s tests -p 'test_*.py' -v
```

Los tests Rust usan SQLite aislada con migraciones y almacenamiento fake; los del incidente y limpieza manual solo usan directorios temporales. La prueba de limpieza requiere Bash, `readlink` y la utilidad `sqlite3`; sustituye únicamente systemd, sin actuar sobre el servicio real. Ninguno ejecuta respaldos ni restauraciones en un servidor real.

## Distribución y operación

- [Despliegue manual Debian 13 amd64, systemd, Caddy, respaldo y Tailscale](docs/DEPLOYMENT.md).
- [Guía opt-in del agente de simulación](docs/DEMO-INCIDENT-AGENT.md). No es una instrucción automática de desarrollo. Solo se activa expresamente y exige respaldo recuperable verificado.
- `bash scripts/package.sh` genera `target/cookie-jar-linux-amd64.tar.gz`. El paquete contiene binario, assets, vista raíz, script opcional y documentación; **no incorpora configuración ni datos**.
- [Resultados de verificación, compatibilidad y caché de compilación](docs/VERIFICATION.md).

## Limpieza manual de la colección

En la VM, ejecuta `sudo cookie-jar-clean-slate` (`/usr/local/bin/cookie-jar-clean-slate`, enlace a `current/bin/cookie-jar-clean-slate`). Es una limpieza normal **destructiva, sin confirmación**, independiente del escenario de incidente. Detiene brevemente la app, vacía `jar_images` y `jars`, elimina todos los uploads bajo `storage/app/private/jars/cookies` y vuelve a arrancar el servicio. No filtra por propietario ni comprueba relaciones, manifiestos o backups. Puede ejecutarse repetidamente aunque la galería ya esté vacía.

Conserva el archivo SQLite, las tablas de usuarios/sesiones/migraciones, contraseña, configuración, binario y respaldos. No reinicia la numeración de IDs. Recarga el dashboard después de ejecutarlo. Se instala siguiendo [DEPLOYMENT.md](docs/DEPLOYMENT.md); crear o instalar el comando no lo ejecuta ni programa limpiezas automáticas. El agente del escenario opt-in usa este mismo comando para el borrado, con autorización y backup verificado previamente según su guía.

## Esquema anterior

Las migraciones PHP originales están en `database/legacy-php/` únicamente como referencia. Las Rust conservan los nombres históricos de creación de `users`, `jars` y `jar_images`; agregan `user_id` nullable, `disk` y un índice de orden. Las fotos nuevas siempre reciben propietario. Las antiguas eran compartidas y permanecen sin dueño, invisibles hasta asignarlas explícitamente tras revisar su procedencia. `rust_sessions` evita reutilizar payloads PHP incompatibles.

Esta entrega crea una SQLite nueva; no convierte automáticamente una base PostgreSQL/MySQL anterior. Si se necesita importar datos, hazlo primero sobre una copia: conserva IDs, hashes Bcrypt, fechas y rutas; ajusta las secuencias/IDs y el registro `migrations` según los archivos de origen. Verifica cada referencia a archivo. El código no utiliza las antiguas columnas de Jetstream ni ofrece 2FA, API tokens o perfiles. No apuntes al origen PHP esperando una conversión automática.
