# Cookie Jar · Laravel Go

Demo privado para una presentación de recuperación con Snapshooter. Laravel Go **0.7.0**, Inertia 3, Vue 3 y Tailwind CSS 4; SQLite y fotos privadas en disco local. El código Rust se conserva como respaldo y no participa en CI.

## Desarrollo

Requiere Go 1.27.5, Clang 21, Node 24 y npm. En Debian 13 o Ubuntu 24.04, `bash scripts/install-clang.sh` instala Clang si falta (requiere curl, gpg y sudo). Desde la raíz de un checkout nuevo:

```sh
cp .env.example .env
mkdir -p storage/app/private
npm ci
npm run build
export CGO_ENABLED=1 CC=clang-21 CXX=clang++-21 CGO_CXXFLAGS='-O2 -g0 -nostdinc++'
go build -trimpath -o target/cookie-jar .
target/cookie-jar key:generate
target/cookie-jar go:migrate
read -rs -p 'Contraseña de demo: ' DEMO_PASSWORD; echo
export DEMO_PASSWORD
target/cookie-jar demo:user
unset DEMO_PASSWORD
target/cookie-jar serve
```

`demo:user` crea `yo@jorgeglz.io`; si existe, no cambia su contraseña. La contraseña acordada se conserva en 1Password, nunca en este repositorio. Abre el puerto 8000 **solo en tu máquina de desarrollo**. Para HMR ejecuta `npm run dev` en otra terminal; no uses el archivo `public/hot` en producción.

### SSR embebido

`INERTIA_SSR=true` renderiza Login, Dashboard y Error en **V8 dentro del proceso Go**.
El navegador hidrata esos nodos; las visitas Inertia siguen recibiendo JSON y las
subidas/descargas no pasan por V8. No hay servidor Node ni un puerto SSR.
`npm run build` genera los assets del navegador y `bootstrap/ssr/renderer.js`;
**ejecútalo antes de compilar o probar Go**. `go:embed` incorpora el renderer y la vista al binario. Node/npm solo se necesitan al compilar. Go descarga la biblioteca estática de V8 como módulo de la plataforma.

Después de cambiar Vue/JS, recompila ambos bundles y Go para mantenerlos sincronizados.
Para HMR usa `INERTIA_SSR=false` y reinicia Go: el renderer embebido no se actualiza
desde Vite. El mismo ajuste desactiva SSR sin recompilar para volver a CSR.

Un único hilo renderiza con un isolate nuevo por página para no compartir props privadas.
La cola admite ocho trabajos y la espera máxima es de dos segundos; error, saturación o
timeout devuelven el documento CSR. V8 no proporciona Node, `fetch`, timers ni un event
loop de I/O; los datos deben llegar en los props desde Go. Solo se ejecuta el bundle
de confianza compilado con la app. No hay aislamiento de proceso ni recuperación ante
un fallo nativo/OOM de V8; no es un sandbox para código de usuarios ni un servicio SSR
general. Vue gestiona los títulos con `<Head>`.

Después de iniciar sesión se abre `/dashboard`: selector múltiple «Subir galletas», drag-and-drop y galería masonry. Formatos JPG, PNG, GIF y WebP, hasta 10 MiB por archivo. Cada foto tiene una instancia independiente de **Inertia `useHttp`** y su propia petición: círculo con progreso real de transporte 0–100 %, estado «Guardando» al terminar el envío y foto persistida solo tras confirmar archivo + registro. Sin WebSockets, polling ni visitas de router que cancelen otra subida.

Los lotes nuevos aparecen antes que los anteriores. Durante la sesión, las tarjetas conservan identidad y orden de selección aunque terminen fuera de orden; éxito/error se resuelven por archivo, los errores se pueden quitar y los resultados no se duplican al actualizar props. Se conservan las dimensiones del preview al sustituirlo. **Tras recargar**, el servidor ordena por fecha e ID de guardado descendentes; el orden de selección no se persiste en el esquema. Esto prioriza estabilidad durante la subida sin añadir columnas de orden.

El servidor valida contenido y genera nombres aleatorios. SQLite guarda los registros; las fotos están en `storage/app/private/jars/cookies/<user-id>/`. `/photos/<id>` autentica y comprueba el propietario antes de servir bytes, con `Cache-Control: private, no-store`. No hay `storage:link` ni servidor público de fotos.

Cada foto guardada ofrece una X en la esquina superior derecha para eliminarla, con confirmación y opción de cancelar. En escritorio aparece al pasar el puntero por la foto o al enfocar sus controles con el teclado; en pantallas estrechas o sin hover permanece visible. `DELETE /photos/<id>` exige sesión, protección CSRF y propiedad; elimina solo esa fila y su archivo en el disco registrado, incluido el `public` histórico. Las rutas inseguras o compartidas requieren revisión y no se borran. Los errores conservan la tarjeta para reintentar; el éxito actualiza el contador y las otras pestañas mediante el canal privado existente. Si Sockudo falla, el borrado HTTP sigue funcionando y las otras pestañas se reconcilian al reconectar.

## Verificación

```sh
npm run build
go test -mod=readonly -trimpath -vet=all -count=1 ./...
go vet -mod=readonly -trimpath ./...
LARAVEL_BYPASS_ENV_CHECK=1 npm test
```

Las pruebas Go incluyen las herramientas operativas y usan SQLite y almacenamiento temporales. `bash scripts/smoke-release.sh` ejecuta la prueba Go del paquete extraído con un usuario desechable, HTTP, CSRF, SSR, subida, descarga y borrado. Ninguna prueba restaura un respaldo real.

GitHub Actions compila, prueba y empaqueta en un solo job, sin secretos ni acceso a la VM. Solo un push a `main` que active CI y pase las pruebas despliega automáticamente. Antes de integrar la rama revisa [el despliegue](docs/AUTO_DEPLOY.md) y verifica la compatibilidad de una copia de los datos.

## Skills y pruebas de Laravel Go

Los [skills de Laravel Go 0.7.0](https://github.com/laravel/go/tree/v0.7.0/.agents/skills) están en `.agents/skills/`, con `inertia-frontend` adaptado a Vue. Para actualizar usa [upgrading-laravel-go](.agents/skills/upgrading-laravel-go/SKILL.md). El script `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh` localiza las guías instaladas.

Las pruebas HTTP de `tests/feature/` usan `tests.New(t)`, factories, `RefreshDatabase` y discos temporales. Ejecutan `go:migrate` para probar el mismo esquema que usa la aplicación. Las pruebas de migración y de fallos al confirmar una transacción necesitan SQLite temporal fuera de la transacción de prueba.

## Distribución y operación

- `go run ./scripts/demo_incident plan --help` muestra las opciones del simulacro de pérdida de fotos. Usa `verify` para comparar una restauración con el manifiesto. La herramienta queda fuera del paquete de producción.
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

`.agents/setup` instala Go **1.27.5**, Clang 21 y, solo si Node no es compatible, Node **24.11.0** con checksum oficial.
Descarga las dependencias Go de la plataforma y compila los assets. No se necesita PHP, Composer, Redis,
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
Completa una vez los pasos `key:generate`, `go:migrate` y `demo:user` de Desarrollo usando
credenciales propias del orb, nunca las del demo desplegado. Configuración, SQLite y fotos
existentes no se sustituyen al repetir los hooks. Setup no escribe claves ni sesiones que
puedan quedar compartidas en un snapshot.

Para comprobarlos localmente, ejecuta `.agents/setup` dos veces y `.agents/resume` dos veces.
Esto comprueba repetición e inicialización, **no** una restauración real de snapshot ni un
ciclo real de pausa/despertar de Amp. Consulta los logs de hooks en
`~/.cache/amp/logs/setup.log` y `resume.log`. Los orbs de Amp son independientes de los
respaldos de Snapshooter y estos hooks no administran el demo en producción.
