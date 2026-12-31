# Despliegue manual · Cookie Jar

Destino confirmado: **Debian 13 Trixie, x86_64/amd64**. URL pública: **https://cookie-jar.jglz.io**. Caddy (`10.0.2.4`) termina HTTPS y conecta por LAN a la VM (`10.0.2.167:8000`). SQLite y fotos residen en disco persistente de esa VM. No se necesita PostgreSQL, S3/Spaces ni rclone.

El acceso de administración está verificado mediante Tailscale SSH como `root` a `100.90.216.32`. Reemplaza `<RELEASE>` y rutas de transferencia por los de cada entrega. Los comandos con `sudo` requieren permisos de administración; en una sesión root puede omitirse `sudo`. No copies literalmente los placeholders. Consulta VERIFICATION.md para distinguir las comprobaciones del orb de las realizadas en la VM.

El [auto-deploy preparado para GitHub Actions](AUTO_DEPLOY.md) usa una identidad OIDC
de GitHub independiente y Tailscale SSH directamente como `root`, sin cuenta adicional
ni sudoers. Cuando un push a `main` activa CI y pasa las pruebas, GitHub Actions despliega
automáticamente sin interruptor ni aprobación por ejecución. Preparar la configuración antes de incorporar
el workflow. No sustituye los procedimientos de recuperación de esta guía.

## 1. Qué compilar y qué subir

El binario **contiene** las migraciones Rust y el renderer Vue SSR ejecutado en V8 embebido.
**No contiene** los JS/CSS del navegador, manifest Vite, vista HTML, `.env`, SQLite ni fotos.
No se necesita Rust, Node, npm, PHP o Laravel CLI en la VM para ejecutar el paquete.
No hay proceso Node, puerto SSR ni bundle SSR externo en la VM. Este cambio de fuente
no actualiza la release ya desplegada; las evidencias históricas siguen en VERIFICATION.md.

Compila en Debian 13 amd64, en la propia VM o en una máquina/CI equivalente. En una máquina de compilación Debian instala `build-essential pkg-config ca-certificates curl git`, Rust 1.99+ vía rustup y Node LTS 24 (o 22.18+/26) desde su distribución oficial; verifica `rustc --version`, `cargo --version`, `node --version` y `npm --version`. No compiles para macOS, Windows ni ARM. Usa el target por defecto `x86_64-unknown-linux-gnu`; no actives `target-cpu=native`, pues podría requerir instrucciones de otra CPU.

```sh
npm ci
npm run build
cargo test --locked
LARAVEL_BYPASS_ENV_CHECK=1 npm test
python3 -m unittest discover -s tests -p 'test_*.py' -v
bash scripts/package.sh
file target/release/cookie-jar
ldd target/release/cookie-jar
sha256sum target/cookie-jar-linux-amd64.tar.gz
```

El script ejecuta `npm ci`, `npm run build` y `cargo build --release --locked`. Entrega `target/cookie-jar-linux-amd64.tar.gz`. Incluye `cookie-jar`, `public/build/manifest.json`, JS/CSS de `public/build/assets/`, icono/robots, `resources/views/app.html`, unidades systemd y firewall, `bin/cookie-jar-clean-slate`, `.env.example`, estas guías y `AGENTS.md` en la raíz para que ohmypi encuentre las instrucciones de operación. No subas `target/debug`, `node_modules`, el `.env` de desarrollo ni la SQLite de desarrollo.

El build frontend también genera `bootstrap/ssr/renderer.js`, que Cargo incorpora al
ejecutable; no lo añadas al tar. Compila frontend **antes** de Rust y publica binario y
assets del mismo build. El crate `v8` descarga una biblioteca estática precompilada
durante su primer build: permite acceso a GitHub desde la máquina de compilación y
conserva la caché. No necesita esa descarga en la VM. La primera petición SSR inicializa
V8; cada render usa un isolate nuevo en un hilo dedicado. Error, cola llena o espera de
dos segundos activan CSR. Un fallo nativo/OOM afecta al proceso Rust; systemd conserva
su política de reinicio, sin prometer aislamiento frente a fallos del motor.

**Compatibilidad:** GNU/Linux amd64 y glibc compatible. La compilación de referencia se hace en Debian 13; no asumas que funciona en Debian 12/Alpine. SQLite está enlazada por la dependencia Rust (`libsqlite3-sys`, compilación bundled); la utilidad `sqlite3` sigue siendo conveniente para administración/backups. Consulta la sección de verificación al final para el `ldd` realmente observado. Si recompilas, repite `ldd`: instala las bibliotecas que reporte, no supongas que sigue siendo idéntico.

## 2. Preparar la VM una sola vez

```sh
sudo apt-get update
sudo apt-get install -y ca-certificates libgcc-s1 libc6 libssl3t64 zlib1g libzstd1 sqlite3 jq curl tar nftables bash coreutils util-linux
```

El agente de despliegue debe comprobar y preparar **usuario y grupo por nombre**, sin fijar UID/GID. Ejecuta este bloque idempotente antes de crear permisos. Si NSS falla, encuentra una cuenta privilegiada o un shell de login, informa del conflicto y no modifica la cuenta existente:

```bash
sudo bash <<'SH'
set -euo pipefail
fail() { printf '%s\n' "$*" >&2; exit 1; }
user=''
group=''
if user=$(getent passwd www-data); then
    IFS=: read -r name _ uid gid _ home shell <<< "$user"
    [[ "$name" == www-data && "$uid" =~ ^[0-9]+$ && "$uid" -ne 0 ]] || fail 'Conflicto de identidad www-data; no se cambia.'
    case "$shell" in /usr/sbin/nologin|/sbin/nologin|/bin/false|/usr/bin/false) ;; *) fail 'www-data tiene shell de login; revisar sin modificarla.' ;; esac
    [[ "$(id -u www-data)" == "$uid" ]] || fail 'NSS/id no coinciden; detenerse.'
else
    status=$?
    [[ "$status" -eq 2 ]] || fail 'Error de NSS al consultar www-data.'
fi
if group=$(getent group www-data); then
    IFS=: read -r name _ gid _ <<< "$group"
    [[ "$name" == www-data && "$gid" =~ ^[0-9]+$ && "$gid" -ne 0 ]] || fail 'Conflicto de grupo www-data; no se cambia.'
else
    status=$?
    [[ "$status" -eq 2 ]] || fail 'Error de NSS al consultar grupo www-data.'
fi
if [[ -z "$group" ]]; then
    groupadd --system www-data || fail 'No se pudo crear el grupo; revisar posible conflicto concurrente.'
fi
if [[ -z "$user" ]]; then
    useradd --system --gid www-data --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin www-data || fail 'No se pudo crear la cuenta; revisar el conflicto.'
fi
getent passwd www-data
getent group www-data
id www-data
SH
```

Reutiliza los IDs reales que devuelve NSS; no ejecutes `usermod`, `groupmod`, ni fuerces un número concreto. No cambies home, shell ni grupos de una cuenta existente. `Group=www-data` y `sudo -g www-data` seleccionan explícitamente el grupo del servicio aunque el grupo primario existente sea diferente. Los comandos de creación no solicitan UID/GID ni crean contraseña/login.

**`www-data` puede estar compartido con otros servicios.** Cualquier proceso con ese mismo UID puede acceder a datos 0700/0600 y al `.env` legible por el grupo; estos permisos no aíslan servicios que comparten identidad. Revisa esos servicios antes de usar una VM compartida. El sandbox de systemd limita al proceso Cookie Jar, no a los otros procesos de ese UID. El usuario SSH de administración debe ser distinto (por ejemplo `cookie-deploy`), nunca habilites login/sudo a `www-data`.

```sh
sudo install -d -o root -g root -m 0755 /srv/cookie-jar /srv/cookie-jar/releases
sudo install -d -o root -g www-data -m 0750 /etc/cookie-jar
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/shared/storage
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/shared/storage/app
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/shared/storage/app/private
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/shared/storage/logs
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/shared/storage/framework
```

SQLite necesita permiso de escritura **en el directorio**, no solo en el archivo, para crear journal/WAL/SHM. Las fotos se crean automáticamente bajo `app/private/jars/cookies/<id>/`; no hay que crear carpetas por usuario ni enlaces públicos. En una instalación previa, con la app detenida y tras verificar rutas/backup, ajusta únicamente el almacenamiento de este demo a `www-data:www-data`, directorios 0700 y archivos 0600; no cambies permisos de `/srv` completo ni sigas symlinks dentro de fotos. No uses 777. `UMask=0077` mantiene privados los archivos nuevos del servicio.

## 3. Instalar el paquete y enlaces persistentes

Transfiere el tar por tu canal de administración. Ejemplo desde tu máquina, por LAN/Tailscale; no implica abrir SSH a Snapshooter:

```sh
scp target/cookie-jar-linux-amd64.tar.gz <USUARIO_SSH>@<IP_PRIVADA_VM>:/var/tmp/
```

En la VM, elige un identificador nuevo, por ejemplo `<RELEASE>=2026-12-02-01`, compara el SHA256 con el origen y extrae:

```sh
sha256sum /var/tmp/cookie-jar-linux-amd64.tar.gz
sudo install -d -o root -g root -m 0755 /srv/cookie-jar/releases/<RELEASE>
sudo tar --no-same-owner -xzf /var/tmp/cookie-jar-linux-amd64.tar.gz -C /srv/cookie-jar/releases/<RELEASE>
sudo chown -R root:root /srv/cookie-jar/releases/<RELEASE>
sudo chmod 0755 /srv/cookie-jar/releases/<RELEASE>/cookie-jar
sudo ln -s /srv/cookie-jar/shared/storage /srv/cookie-jar/releases/<RELEASE>/storage
sudo ln -s /etc/cookie-jar/app.env /srv/cookie-jar/releases/<RELEASE>/.env
sudo ln -s /srv/cookie-jar/releases/<RELEASE> /srv/cookie-jar/current
```

`current` se crea así solo la primera vez. Para futuras versiones usa el procedimiento de actualización. La base y las fotos están fuera de `releases`; nunca copies un `storage` vacío sobre el persistente.

## 4. Configuración de producción

```sh
sudo install -o root -g www-data -m 0640 /srv/cookie-jar/current/.env.example /etc/cookie-jar/app.env
sudoedit /etc/cookie-jar/app.env
```

Este es el contenido de producción recomendado, con los placeholders sustituidos:

```dotenv
APP_NAME="Cookie Jar"
APP_ENV=production
APP_DEBUG=false
APP_KEY=<GENERAR_EN_EL_SIGUIENTE_PASO>
APP_URL=https://cookie-jar.jglz.io
SERVER_HOST=10.0.2.167
SERVER_PORT=8000
SERVER_SHUTDOWN_TIMEOUT=20
TRUSTED_PROXIES=10.0.2.4
DB_CONNECTION=sqlite
DATABASE_URL=sqlite:///srv/cookie-jar/shared/storage/app/database.sqlite?mode=rwc
FILESYSTEM_DISK=local
SESSION_DRIVER=database
SESSION_TABLE=rust_sessions
SESSION_COOKIE=cookie_jar_rust_session
SESSION_SECURE_COOKIE=true
SESSION_SAME_SITE=lax
SESSION_LIFETIME=120
CACHE_STORE=memory
INERTIA_SSR=true
OTEL_SDK_DISABLED=true
```

`APP_BASE_PATH=/srv/cookie-jar/current` lo establece systemd. El directorio `storage` dentro de esa base es un symlink al persistente; por eso el disco `local` del framework resuelve a `/srv/cookie-jar/shared/storage/app/private`. No pongas secretos en argumentos CLI, unidades versionadas o el chat. No mantengas `DEMO_PASSWORD` en el `.env` después de crear la cuenta. No uses un `EnvironmentFile` alternativo con valores diferentes de los de este `.env`.

Al actualizar una instalación existente, habilita `INERTIA_SSR=true` en su configuración
solo junto al nuevo binario validado; copiar `.env.example` no cambia el `.env` existente.
`INERTIA_SSR=false` y un reinicio vuelven a CSR sin cambiar datos ni recompilar.
No se añaden migraciones, procesos ni permisos de escritura para SSR. Las interacciones,
el login y las subidas siguen necesitando JavaScript del navegador; SSR no es una versión
sin JavaScript ni cambia lo que Snapshooter debe respaldar.

**Directorio de trabajo:** Laravel Rust 0.1.4 lee `.env` desde el cwd, no desde `APP_BASE_PATH`. Ejecuta los comandos desde la release correspondiente. `APP_BASE_PATH` resuelve assets/storage pero no sustituye ese `cd`; ejecutarlos como `www-data` heredando `/root` falla por permisos. systemd ya fija `WorkingDirectory` correctamente.

`TRUSTED_PROXIES` es la IP **de origen que ve la VM**, por LAN o Tailscale, no la IP del visitante ni necesariamente la IP WAN. Acepta una lista separada por comas o CIDR estrechos. No uses `*`. Sin este ajuste Laravel ignoraría los encabezados de HTTPS/IP del proxy. En producción el framework también comprueba el Host contra `APP_URL`.

Genera una clave (se muestra solo en tu terminal) y guárdala en `APP_KEY` mediante `sudoedit`. Conserva una copia segura para recuperar el servicio:

```sh
cd /srv/cookie-jar/current
sudo -u www-data -g www-data env APP_BASE_PATH=/srv/cookie-jar/current /srv/cookie-jar/current/cookie-jar key:generate --show
sudoedit /etc/cookie-jar/app.env
```

No regeneres la clave al actualizar ni después de restaurar. La clave de desarrollo no se usa en producción.

## 5. Inicializar SQLite, migraciones y cuenta

No hay servidor SQLite que instalar/activar ni usuario SQL. El servicio usa la identidad Unix `www-data:www-data`; otros procesos del mismo UID no quedan aislados de ese archivo. Créalo **solo si no existe**:

```sh
cd /srv/cookie-jar/current
sudo test -e /srv/cookie-jar/shared/storage/app/database.sqlite || sudo install -o www-data -g www-data -m 0600 /dev/null /srv/cookie-jar/shared/storage/app/database.sqlite
sudo -u www-data -g www-data env APP_BASE_PATH=/srv/cookie-jar/current /srv/cookie-jar/current/cookie-jar migrate --force
sudo -u www-data -g www-data env APP_BASE_PATH=/srv/cookie-jar/current /srv/cookie-jar/current/cookie-jar migrate:status
sudo -u www-data -g www-data sqlite3 /srv/cookie-jar/shared/storage/app/database.sqlite 'PRAGMA integrity_check;'
```

Se crean `users`, `jars`, `jar_images`, `rust_sessions` y el registro de migraciones. La primera subida crea el frasco `cookies`. Las migraciones son forward-only; **no ejecutes `migrate:fresh`**, que elimina datos. No se requiere seeder adicional ni `storage:link`.

Crear la cuenta, desde Bash en la VM. Introduce la contraseña acordada guardada en 1Password; `read -s` no la muestra ni la deja en el historial:

```bash
cd /srv/cookie-jar/current
read -rs -p 'Contraseña de demo: ' DEMO_PASSWORD; echo
export DEMO_PASSWORD
sudo --preserve-env=DEMO_PASSWORD -u www-data -g www-data env APP_BASE_PATH=/srv/cookie-jar/current /srv/cookie-jar/current/cookie-jar demo:user
unset DEMO_PASSWORD
```

El comando exige al menos 12 caracteres y como máximo 72 bytes, guarda Bcrypt y crea `yo@jorgeglz.io`. Es idempotente: si existe no cambia su contraseña ni borra nada. Si `sudo` no permite preservar esa variable, un administrador debe permitir **solo ese comando/variable**, o ejecutarlo en una sesión de administración con el entorno controlado; no pases la contraseña en la línea de comandos. No hay formulario ni endpoint de registro público.

## 6. systemd: arranque, fallos y logs

Instala el filtro dedicado de puertos 8000/8080 antes de iniciar la app o Sockudo.
`firewall.nft` reemplaza atómicamente **solo** `table inet cookie_jar`; no vacía el ruleset
ni toca cadenas de Tailscale, SSH u otros puertos. Permite Caddy `10.0.2.4` y tráfico
local; rechaza otros orígenes a ambos puertos (también IPv6). Revisa esa IP si cambia
Caddy. No habilites un servicio nftables genérico que cargue un `flush ruleset`.

Los orígenes `current/deploy/...` siguientes presuponen el paquete manual del paso 3.
Si `current` procede de auto-deploy, **no contiene `deploy/` deliberadamente**: usa
como origen el directorio de aprovisionamiento/checkout revisado por el administrador,
con instalador, licencia y unidades vecinos. No amplíes la allowlist ni ejecutes
archivos privilegiados de un upload CI para obtenerlos.

```sh
sudo install -o root -g root -m 0644 /srv/cookie-jar/current/deploy/firewall.nft /etc/cookie-jar/firewall.nft
sudo nft --check -f /etc/cookie-jar/firewall.nft
sudo install -o root -g root -m 0644 /srv/cookie-jar/current/deploy/cookie-jar.service /srv/cookie-jar/current/deploy/cookie-jar-firewall.service /etc/systemd/system/
# Solo desde fuentes/paquete revisados por el administrador, nunca desde un tar no revisado:
sudo bash /srv/cookie-jar/current/deploy/install-sockudo
sudo systemd-analyze verify /etc/systemd/system/cookie-jar.service /etc/systemd/system/cookie-jar-firewall.service /etc/systemd/system/cookie-jar-sockudo.service
sudo systemctl daemon-reload
sudo systemctl enable --now cookie-jar
sudo systemctl status cookie-jar --no-pager
sudo journalctl -u cookie-jar -n 100 --no-pager
sudo journalctl -u cookie-jar -f
```

La unidad incluida exige que `cookie-jar-firewall.service` se aplique antes de arrancar, ejecuta como `www-data:www-data`, reinicia tras fallos (`Restart=on-failure`, pausa de 5 s), habilita inicio al arrancar y concede escritura solo a `shared/storage`. Salidas van a journald; el framework también puede escribir en `storage/logs`. Cuenta con 20 s para apagado limpio y systemd espera 30 s. Tras varios fallos en un minuto revisa logs y usa `sudo systemctl reset-failed cookie-jar` antes de reintentar.

```sh
sudo systemctl restart cookie-jar
sudo systemctl stop cookie-jar
sudo systemctl start cookie-jar
```

### Sockudo: instalación fijada y activación separada

`deploy/install-sockudo` instala **Sockudo 5.3.0 Linux amd64 GNU** desde el release
oficial `sockudo/sockudo`, sin `curl | sh`, compiladores ni `latest`. Verifica SHA256
del tar (`cf815ea065659b352f09532a8e4049cda19089202a8ff7ae996558d7d965e9e5`)
y del ELF extraído (`c2d1f34d26db614ca98047b36d88a81b17915991d1d2ef0963f6070503c86ac4`)
antes de ejecutarlo. Los pins están en el script revisable; no se confía únicamente
en un checksum descargado junto al artefacto. No es una firma independiente del autor.
Requiere HTTPS saliente a GitHub y sus hosts de assets en la primera instalación.

Instala archivos root:root 0755 en `/usr/local/lib/sockudo/5.3.0/sockudo`, con licencia
MIT 0644, y cambia atómicamente `/usr/local/bin/sockudo`. Repetir comprueba los bytes
instalados sin descargar de nuevo; una copia alterada falla, no se sobreescribe a ciegas.
Un checksum/descarga/biblioteca ausente no cambia el enlace activo ni las unidades.
Comprueba bibliotecas con `ldd` y ejecución `--version` como `www-data:www-data`.
El GNU oficial necesita libssl.so.3, libcrypto.so.3, libz.so.1 y libzstd.so.1, además
de libc/libm/libgcc; los paquetes Debian 13 del paso 2 los suministran. No se ha
probado Debian 12, Alpine, ARM ni la CPU de la VM con este nuevo ejecutable.

El instalador añade las bibliotecas Debian que falten, copia solo la unidad Sockudo
y hace `daemon-reload`. No habilita ni arranca Sockudo y conserva la unidad HTTP,
el `.env`, los datos y el firewall activo.
No es una transacción sobre toda la configuración del host: si falla al copiar una
unidad, corregir permisos/disco y repetir antes de activar. El tar contiene el instalador
y licencia, no el ELF de Sockudo. Auto-deploy ejecuta el instalador del mismo commit
de `main` por un canal separado del tar, antes de la pausa de HTTP. La VM no necesita
tener Sockudo ni un helper actualizado antes del push (ver [AUTO_DEPLOY.md](AUTO_DEPLOY.md)).

La aplicación registra `SockudoServiceProvider` del SDK oficial
[`sockudo-laravel-rust` 0.2.0](https://github.com/sockudo/sockudo/tree/59273366f71c853d528a64678ef3a6059a1c7309/server-sdks/sockudo-laravel-rust),
fijado al commit `59273366f71c853d528a64678ef3a6059a1c7309` en Cargo.toml/lock.
El crate aún no aparece en crates.io en la consulta realizada; el build descarga
ese commit por HTTPS de GitHub, incluido su cliente `sockudo-http` 2.2.0 del mismo
repositorio. `--locked` conserva la revisión; no seguir `master` ni ejecutar un
`cargo update` como parte de un deploy. El SDK y el servidor 5.3.0 tienen versiones
independientes. El SDK registra configuración, cliente y conexión de broadcasting;
no instala ni supervisa el servidor. Echo sigue usando su transporte Pusher compatible,
sin activar V2 ni tokens de capacidad para esta galería privada.

El launcher usa `/usr/local/bin/sockudo` por defecto, también desde comandos Laravel;
`SOCKUDO_BINARY` permite solo ruta absoluta. No depende del PATH ni de `/root`.
`cookie-jar sockudo:start` carga el mismo `.env` que HTTP desde cwd, copia solo las
variables necesarias al hijo desde `SockudoConfig` del SDK y hace `exec`: systemd
supervisa directamente Sockudo.
No hay shell que interprete el `.env`, secreto en argumentos, segunda copia de
credenciales ni `EnvironmentFile` con sintaxis distinta. Cambia cwd a `/` después de
cargar Laravel para evitar el descubrimiento de `config/config.*` de la release;
no crees `/config/config.toml` ni `/config/config.json` en este host.
`LimitCORE=0` evita coredumps del proceso con secretos. No uses `set -x`, `ps e`,
`/proc/*/environ` ni dumps de configuración en diagnósticos compartidos. Root y otros
procesos del mismo UID pueden leer su entorno: no hay aislamiento de secretos entre
servicios `www-data`.

Por defecto `BROADCAST_CONNECTION=discard` conserva HTTP sin sockets y el comando
termina correctamente sin lanzar Sockudo. Para habilitar live **solo junto al binario
nuevo**, genera credenciales distintas de los dummy locales, guárdalas con `sudoedit`
en `/etc/cookie-jar/app.env` (root:www-data 0640) y revisa estos valores:

```dotenv
BROADCAST_CONNECTION=sockudo
SOCKUDO_APP_ID=<ID_NUEVO>
SOCKUDO_APP_KEY=<CLAVE_PUBLICA_ALEATORIA>
SOCKUDO_APP_SECRET=<SECRETO_ALEATORIO_LARGO>
SOCKUDO_HOST=10.0.2.167
SOCKUDO_PORT=8080
SOCKUDO_SCHEME=http
SOCKUDO_TIMEOUT=1
SOCKUDO_BINARY=/usr/local/bin/sockudo
SOCKUDO_LISTEN_HOST=10.0.2.167
SOCKUDO_LISTEN_PORT=8080
SOCKUDO_PUBLIC_HOST=cookie-jar.jglz.io
SOCKUDO_PUBLIC_PORT=443
SOCKUDO_PUBLIC_TLS=true
SOCKUDO_ALLOW_MEMORY_DRIVERS=true
```

`SOCKUDO_HOST/PORT/SCHEME` son el endpoint HTTP del publisher SDK;
`SOCKUDO_LISTEN_HOST/PORT` son el bind del servidor;
`SOCKUDO_PUBLIC_HOST/PORT/TLS` son la dirección del navegador. No deben confundirse:
un bind comodín no es una dirección de publicación y un hostname público no obliga
a enviar el API firmado por Caddy. El SDK tiene puerto por defecto 6001 y timeout
de diez segundos; aquí se configuran explícitamente 8080 y un segundo. La subida
conserva además su límite externo de un segundo aunque cambie el timeout del SDK.
Los errores de notificación nunca revierten una foto persistida.

Para migrar desde el PoC anterior, conserva una copia privada de la configuración y
detén ambos servicios antes de cambiar binario/config. Renombra `REVERB_APP_ID/KEY/SECRET`
a `SOCKUDO_APP_ID/KEY/SECRET`, mueve `REVERB_HOST/PORT/SCHEME` al endpoint
`SOCKUDO_HOST/PORT/SCHEME`, y mueve el antiguo bind `SOCKUDO_HOST/PORT` a
`SOCKUDO_LISTEN_HOST/PORT`. Selecciona `BROADCAST_CONNECTION=sockudo` y conserva
los valores públicos y el opt-in. No se reescribe `.env` ni se rotan credenciales
automáticamente; no basta cambiar el nombre de la conexión. Un rollback al binario
del PoC requiere restaurar también su configuración `reverb` y sus nombres antiguos
antes de arrancar ambos procesos. SQLite/fotos no cambian por esta migración.

**Decisión explícita pendiente:** fuera de `APP_ENV=local`, el launcher falla sin
`SOCKUDO_ALLOW_MEMORY_DRIVERS=true`. Este opt-in reconoce backends memory/local de
un único nodo; pasa `ENVIRONMENT=production` a Sockudo, no simula desarrollo. El
release oficial exige además `PUSH_ALLOW_MEMORY_DRIVERS=true` aunque esta app no
use push móvil; el launcher lo establece únicamente después del guard. Upstream
advierte que esos drivers son para desarrollo/pruebas. No implica entrega durable,
HA, push móvil ni una configuración de producción general recomendada. Si ese
riesgo no es aceptable, mantener `discard` y diseñar backends persistentes antes de
activar. Reiniciar pierde sockets/rate limits/colas en memoria, nunca SQLite/fotos.

Con firewall y Caddy revisados, durante una ventana autorizada:

```sh
sudo systemctl restart cookie-jar-firewall
sudo systemctl enable cookie-jar-sockudo
sudo systemctl restart cookie-jar
sudo systemctl is-active cookie-jar cookie-jar-sockudo
sudo journalctl -u cookie-jar-sockudo -n 50 --no-pager
```

`enable` añade Sockudo a `cookie-jar.service.wants` sin cambiar la unidad HTTP;
`PartOf` lo detiene/reinicia al detener/reiniciar
la app; `Before` ordena procesos, **no espera disponibilidad de sockets**. Un fallo
de Sockudo no detiene HTTP. Cada unidad reinicia sus propios fallos y limita bucles.
El helper de auto-deploy exige además Sockudo activo si su unidad está habilitada;
esto no prueba el handshake WSS ni la publicación/autorización de eventos.

Para volver a HTTP sin live: poner `BROADCAST_CONNECTION=discard`, ejecutar
`systemctl disable --now cookie-jar-sockudo` y reiniciar `cookie-jar`.
No cambies permisos/autorización de fotos.

### Limpieza manual entre pruebas

Instala una vez el acceso al comando incluido en cada release:

```sh
sudo install -d -o root -g root -m 0755 /usr/local/bin
sudo ln -s /srv/cookie-jar/current/bin/cookie-jar-clean-slate /usr/local/bin/cookie-jar-clean-slate
```

Para dejar la colección vacía cuando tú quieras, desde cualquier directorio:

```sh
sudo cookie-jar-clean-slate
```

**Borrado inmediato, sin confirmación ni backup automático.** El comando detiene `cookie-jar`, ejecuta `DELETE FROM jar_images` y `DELETE FROM jars` sin filtros ni comprobación de relaciones, borra el directorio de uploads `storage/app/private/jars/cookies` y arranca de nuevo la app. Conserva el archivo SQLite, usuarios, contraseñas, sesiones, esquema/migraciones, configuración y respaldos; no reinicia IDs. Si falla un comando de limpieza, intenta arrancar el servicio igualmente y devuelve el error. Requiere root, Bash, coreutils, sqlite3 y systemd, disponibles en esta VM. Resuelve el almacenamiento junto a la release real para funcionar también a través del enlace de `/usr/local/bin`.

Es una herramienta manual del operador: no se ejecuta al instalarla ni se programa automáticamente. Tras ejecutarla, recarga el dashboard; una pestaña abierta puede seguir mostrando imágenes ya descargadas.

## 7. Caddy en el servidor de casa

Configura DNS de `cookie-jar.jglz.io` hacia Caddy y los requisitos ACME que uses para HTTPS. Caddy (`10.0.2.4`) debe alcanzar `10.0.2.167:8000`. La app escucha solo en la IP LAN; limita además el firewall de la VM para que **solo Caddy** alcance 8000, sin alterar las cadenas gestionadas por Tailscale. No abras el puerto 8000 a Internet. Si Caddy y VM hablan por una red no confiable, usa Tailscale o TLS interno verificado.

Añade a tu Caddyfile existente, no lo sustituyas entero:

```caddyfile
cookie-jar.jglz.io {
    encode zstd gzip
    handle /app/* {
        reverse_proxy 10.0.2.167:8080
    }
    handle {
        reverse_proxy 10.0.2.167:8000
    }
}
```

```sh
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
sudo systemctl reload caddy
```

Caddy preserva el Host del upstream HTTP y genera `X-Forwarded-For`, `X-Forwarded-Proto` y `X-Forwarded-Host`; no necesitas reescribirlos manualmente. Si hay otro proxy/CDN delante, configura sus rangos confiables en Caddy siguiendo su documentación y verifica la IP real; no confíes en encabezados arbitrarios. Recomendación: para la presentación, evita otra caché/CDN y empieza con esta configuración mínima. No habilites reintentos de POST que puedan duplicar subidas.

El matcher `/app/*` conserva la ruta y admite upgrades WebSocket automáticamente;
no uses `handle_path` que quite el prefijo. **No publiques `/apps/*`**, API firmada
de eventos, ni health/métricas/admin de Sockudo. `/broadcasting/auth`, subidas y
`/photos/*` siguen en Laravel con sesión/CSRF/propietario. El Origin permitido por
Sockudo es el `APP_URL` exacto (scheme/host/puerto, sin subruta); usa el mismo origen
HTTPS/WSS para el navegador. La key es pública, el secret no se comparte en props.
No añadas `*` para resolver fallos de Origin. Una capa CDN debe permitir WebSocket
y no cachear auth/fotos. Como Caddy está en otro equipo, loopback:8080 no sirve:
los valores de arriba usan LAN y firewall limitado a Caddy. Si no confías en esa LAN,
elige Tailscale o TLS interno verificado antes de activar, no abras 8080 a Internet.

**Assets e imágenes:** Laravel Rust sirve `public/build/assets/...` desde `public`, carga el manifest y renderiza `resources/views/app.html`. Todas las rutas se envían al mismo upstream. Una imagen usa URL `/photos/42`; su ruta interna puede ser `shared/storage/app/private/jars/cookies/1/<aleatorio>.jpg`. La ruta verifica sesión y `user_id` y luego transmite el archivo. **No uses `root`/`file_server` para `storage`, alias a fotos o `storage:link`**: saltarían la autorización. El mount local del framework es privado y requiere firma; la galería no depende de él. No pongas una caché pública delante de `/photos`, `/dashboard`, `/login` o respuestas con cookies. Si añades un límite de cuerpo en Caddy, debe permitir al menos 11 MiB por petición; Laravel acepta 16 MiB de formulario y valida 10 MiB de imagen.

## 8. Comprobaciones después de instalar

Desde la VM, el Host correcto evita el rechazo de hosts en producción:

```sh
curl -i -H 'Host: cookie-jar.jglz.io' http://10.0.2.167:8000/up
curl -I https://cookie-jar.jglz.io/login
curl -I https://cookie-jar.jglz.io/dashboard
curl -I https://cookie-jar.jglz.io/photos/1
```

Espera `/up` 200; `/login` 200; dashboard y fotos sin sesión redirigen a `/login`. La foto 1 puede no existir todavía, pero un visitante anónimo no debe obtener bytes de imagen. Inicia sesión en el navegador: debe ir directo al dashboard vacío. Sube varias imágenes, arrastra otra, recarga y comprueba que siguen ordenadas y visibles. En Network, `/build/assets/...` y `/photos/<id>` deben dar 200 sin errores mixed-content/CSRF. Copia una URL de foto en una ventana privada: debe pedir login. `/register` debe dar 404. Verifica que ni `.env` ni rutas directas de `storage` sean accesibles. Reinicia el servicio y confirma persistencia.

Si ves 419, comprueba dominio/HTTPS, cookies seguras y `TRUSTED_PROXIES`; no desactives CSRF. Un 502 de Caddy suele requerir revisar `systemctl status`, puerto, IP y firewall. Un 500 por assets requiere comprobar `public/build/manifest.json`, vista raíz, `APP_BASE_PATH` y permisos. En producción el manifest/vista se cachean al arrancar: reinicia después de cambiarlos.

Con live habilitado, verifica también dos sesiones/pestañas del mismo propietario:
una subida HTTP 200 actualiza la otra por WSS y recarga parcial `photos`, sin bytes
de imagen en eventos ni tarjetas duplicadas. Otra cuenta y un anónimo no autorizan
ese canal ni descargan la foto. Detener solo Sockudo debe dejar subir/descargar por
HTTP; al arrancarlo las pestañas se reconcilian desde SQLite. Verifica `/apps/*`
inaccesible públicamente y un Origin ajeno rechazado. Ningún `/up` o servicio
`active` sustituye esta prueba. La revocación de sockets de dispositivos remotos
no es inmediata; ver límites del [PoC](SOCKUDO_POC.md).

## 9. Actualizar sin perder SQLite ni fotos

1. Compila y prueba un paquete nuevo, verifica su checksum y extrae en otro `releases/<RELEASE_NUEVA>` como en el paso 3. Crea los mismos enlaces `storage` y `.env` en la nueva release. No cambies los datos persistentes ni vuelvas a instalar el `.env.example` sobre la configuración real.
2. Verifica un backup recuperable. Detén la app para una ventana de mantenimiento corta.
3. Aplica migraciones usando **el binario nuevo** con su base nueva; luego cambia el symlink y arranca:

```sh
sudo systemctl stop cookie-jar
cd /srv/cookie-jar/releases/<RELEASE_NUEVA>
sudo -u www-data -g www-data env APP_BASE_PATH=/srv/cookie-jar/releases/<RELEASE_NUEVA> /srv/cookie-jar/releases/<RELEASE_NUEVA>/cookie-jar migrate --force
sudo ln -s /srv/cookie-jar/releases/<RELEASE_NUEVA> /srv/cookie-jar/current.new
sudo mv -Tf /srv/cookie-jar/current.new /srv/cookie-jar/current
sudo systemctl start cookie-jar
sudo journalctl -u cookie-jar -n 50 --no-pager
```

Repite las comprobaciones HTTP y de fotos. Conserva la release anterior hasta validar. Volver el symlink solo revierte código/assets, **no** la base ni una migración incompatible; no ejecutes una restauración sin decidir qué datos se perderían. SQLite/fotos permanecen en `shared/storage` aunque cambies `current`.

La unidad `PartOf` detiene también Sockudo durante la pausa y `Wants` lo vuelve a
arrancar desde la release nueva si está habilitado. El auto-deploy aprovisiona la
versión del instalador de ese commit. Antes de habilitar live por primera vez hay que
configurar firewall, Caddy y `.env`. Para cambiar la versión del servidor revisa el
pin, ambos hashes, licencia, dependencias y guard/config en `install-sockudo` y conserva
la versión anterior; no cambies el pin sin planificar también el siguiente reinicio.
Actualizar el SDK exige revisar explícitamente el commit Git y el lockfile y repetir
auth privada, publish/exclusión del emisor, outage y reconexión contra el servidor
fijado; no supone actualizar el ELF ni habilitar Protocol V2.
El enlace estable solo cambia procesos futuros. Prueba de nuevo auth, publish,
reconexión y outage antes de retirar el ejecutable previo; nunca borres versiones
ni backups automáticamente. El `.env` compartido no retrocede con `current`.

Para rollback del servidor, detener ambos servicios y cambiar atómicamente
`/usr/local/bin/sockudo` al ejecutable anterior verificado; no volver a ejecutar el
instalador nuevo, que seleccionaría su pin. Restituir configuración compatible y
arrancar/verificar. Para volver a una app **anterior al PoC**, además detener y
deshabilitar Sockudo: ese binario no conoce `sockudo:start` y la unidad HTTP no
debe pedir el servicio. Un fallo post-migración del
helper deja ambos servicios detenidos y requiere decidir compatibilidad/restauración;
no debe arrancarse automáticamente un binario viejo contra una SQLite incompatible.

## 10. Snapshooter Agent y respaldos coherentes

El [Agent oficial](https://docs.digitalocean.com/products/snapshooter/how-to/connect-using-agent/) inicia una conexión persistente saliente hacia Snapshooter: **no necesita un puerto SSH entrante para Snapshooter**. Necesita red saliente/DNS hacia su servicio y destino de backup. Desde su panel crea el token y copia el instalador generado para Linux amd64. Revísalo y ejecútalo en la VM solo cuando decidas instalar. No incluyas el token en Git o en esta guía. La documentación verifica el servicio automático con `systemctl status snapshooter`; el nombre es distinto de `cookie-jar`. La app no necesita permisos del agente.

Configura un trabajo de archivos del Agent sobre un **conjunto consistente**, no una copia ciega de `database.sqlite` mientras se escribe. Respaldar SQLite sola en caliente puede omitir WAL; copiar el WAL y la base en momentos distintos tampoco garantiza coherencia. Además, SQLite y fotos tienen que corresponder al mismo instante.

Para este demo sencillo se recomienda: detener `cookie-jar`, crear un conjunto de staging fuera del almacenamiento activo, usar el backup API de SQLite (`sqlite3 ... '.backup ...'`), copiar las fotos mientras la app sigue detenida, comprobar integridad, reiniciar la app y dejar que el trabajo de archivos de Snapshooter respalde ese conjunto **inmutable**. También se puede respaldar todo el directorio con la app detenida durante el trabajo completo. No elimines archivos WAL/SHM manualmente sobre una base activa.

Ejemplo manual para preparar un conjunto; `<SET>` debe ser nuevo y no debe solaparse con `shared/storage`:

```sh
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/backup-staging/<SET>
sudo systemctl stop cookie-jar
sudo -u www-data -g www-data sqlite3 /srv/cookie-jar/shared/storage/app/database.sqlite ".backup '/srv/cookie-jar/backup-staging/<SET>/database.sqlite'"
sudo -u www-data -g www-data cp -a /srv/cookie-jar/shared/storage/app/private /srv/cookie-jar/backup-staging/<SET>/photos
sudo -u www-data -g www-data sqlite3 /srv/cookie-jar/backup-staging/<SET>/database.sqlite 'PRAGMA integrity_check;'
sudo systemctl start cookie-jar
```

Espera `ok`; si cualquier paso falla, no marques el conjunto como listo, revisa el error y devuelve el servicio al estado decidido. No sobreescribas un conjunto anterior. En el panel configura el trabajo de archivos para ese conjunto, el destino, cifrado, frecuencia y retención. Para automatizar staging con hooks usa únicamente los hooks documentados por el producto y prueba su comportamiento; esta guía no inventa una CLI de Snapshooter. No se ha ejecutado ningún trabajo real.

Respalda además `/etc/cookie-jar/app.env`/`APP_KEY` con acceso restringido y cifrado, las unidades/Caddyfile y la versión del paquete o fuente+lockfiles necesarios para reproducirlo. El token del Agent se gestiona como secreto por separado. Los logs no son necesarios para reconstruir la galería. Un backup remoto de SQLite **sin** las fotos, o fotos sin SQLite, no recupera el estado completo.

Comprueba en Snapshooter éxito, hora, retención y capacidad real de descargar/restaurar un conjunto. Extrae una copia a un directorio de recuperación distinto, verifica la integridad SQLite y los registros/archivos de fotos, incluidos sus hashes cuando estén disponibles. No confundas staging en el mismo disco con un backup externo: perder la VM perdería ambos. La ventana de recuperación depende de los backups disponibles; no se prometen cinco minutos exactos.

### Restauración normal de un respaldo

1. Acuerda el punto de recuperación y qué cambios posteriores se perderían antes de reemplazar datos activos. Descarga el backup a un directorio nuevo, fuera de `shared/storage`, y conserva intactos el respaldo y los puntos de recuperación. No restaures directamente sobre la app en ejecución.
2. Verifica que la copia contiene `database.sqlite` y `photos` del mismo conjunto. `sqlite3 <COPIA>/database.sqlite 'PRAGMA integrity_check;'` debe imprimir `ok`. Comprueba las referencias de fotos y sus archivos. Una prueba con fixtures o un trabajo marcado como exitoso no sustituye esta verificación.
3. Con autorización para restaurar, detén `cookie-jar` y cualquier otro escritor. Conserva fuera de `storage` el estado actual de SQLite, sus sidecars WAL/SHM si existen y las fotos, para poder volver atrás. Sustituye la SQLite y el directorio `private` por el conjunto recuperado, sin mezclar archivos WAL antiguos con la base restaurada ni mezclar fotos de distintos puntos.
4. Devuelve la propiedad `www-data:www-data`, directorios 0700 y archivos 0600 únicamente al almacenamiento restaurado de esta app. Conserva `.env` y `APP_KEY`; no recrees la cuenta ni ejecutes `migrate:fresh`. Si el esquema del backup es anterior, decide qué versión del binario corresponde antes de aplicar migraciones.
5. Arranca el servicio y verifica integridad, login, número y orden de fotos, descargas autenticadas y rechazo sin sesión. Revisa logs y registra el backup utilizado y cualquier ventana de pérdida real. No elimines el estado anterior ni los backups históricos hasta validar el resultado.

## 11. Administración por Tailscale

Sí, un orb puede alcanzar la VM por Tailscale según [la documentación de Amp](https://ampcode.com/docs/orbs/customizing#use-tailscale). Primero prepara la VM Debian 13 amd64, únela a tu tailnet y autoriza al orb **solo** hacia esa VM y los puertos necesarios (SSH/Tailscale SSH y, si se decide, 8000 para verificación). Tailscale aporta conectividad, no una shell: hace falta SSH con identidad autorizada o Tailscale SSH y una política que lo permita, más permisos para instalar archivos y administrar systemd. Restringe las reglas y revoca el acceso temporal al terminar.

`.agents/setup` instala únicamente los binarios de Tailscale. Ni setup ni resume inician el servicio o autentican el orb. Para una tarea autorizada, inicia `tailscaled` como servicio supervisado de Amp con `--state=mem:` y `--tun=userspace-networking`. Usa las variables de proyecto `TAILSCALE_CLIENT_ID` y `TAILSCALE_AUDIENCE` con OIDC de alcance **de proyecto** (`amp orb id-token --subject-scope project`). Solicita un nodo efímero con `--advertise-tags=tag:ampcode-cookie-jar`. Al terminar, cierra la sesión con `tailscale logout` y detén el servicio.

El nodo efímero tiene acceso TCP 22 y Tailscale SSH como root hacia `tag:cookie-jar-vm`; la VM es `100.90.216.32`. El cliente supervisado del orb usa userspace, no acepta DNS ni rutas y no usa exit node. En este orb link-local requiere `TS_ASSUME_NETWORK_UP_FOR_TEST=1` para que Tailscale no pause el cliente de control; no se desactiva ninguna validación OIDC, de host ni de política SSH. El tráfico Caddy→app usa LAN, no requiere abrir 8000 al orb. No pegues claves o tokens en un chat.

## 12. Evidencia de esta entrega

Laravel Rust 0.1.4 beta, Rust 1.100.1 sobre Debian 13 amd64; frontend Vue/Inertia compilado con Vite. Las rutas y comandos se contrastaron con el CLI real y las [guías oficiales de instalación](https://laravel.com/rust/docs), [filesystem](https://laravel.com/rust/docs/filesystem), [deploy](https://laravel.com/rust/docs/deployment), autenticación, sesiones y migraciones, además de documentación versionada dentro del crate 0.1.4. Caddy usa los [defaults oficiales de reverse_proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy). Ver `docs/VERIFICATION.md` para resultados, runtime y limitaciones concretas, sin confundir comprobaciones en el orb con un despliegue real.
