# Verificación de la migración

Comprobaciones realizadas el 2 de diciembre de 2026. Las pruebas automatizadas y compilación se ejecutaron en un orb Debian 13 Trixie amd64; el despliegue y las comprobaciones públicas posteriores se detallan abajo por separado. Laravel Rust 0.1.4 beta; Rust 1.100.1, Node 26.13.1, Inertia Vue 3.11.0, Vue 3, Tailwind CSS 4 y Vite 8.4.1. Estas comprobaciones no acreditan una restauración real de Snapshooter.

## Pruebas ejecutadas

- `cargo test --locked`: **4 pruebas HTTP aprobadas**. Login incorrecto/correcto, acceso privado, logout, ausencia de registro público; subida/listado/descarga por propietario, orden descendente, rechazo de contenido inválido y esquema histórico. Las descargas privadas exigen `Cache-Control: private, no-store`.
- `cargo clippy --all-targets -- -D warnings`: aprobado, sin warnings.
- `npm test`: **3 pruebas Vue aprobadas**, usando el `useHttp` real instalado y sustituyendo únicamente la frontera de transporte. Cubren selector múltiple, drag-and-drop, progreso independiente, distinción entre transporte completo y confirmación del servidor, azul terminando antes que rojo, éxito/error mezclados, identidad DOM, dimensiones, nuevos lotes, props sin duplicados y errores de sesión/validación.
- `npm run build`: aprobado; genera manifest, CSS Tailwind y JS Vue/Inertia en `public/build`.
- `python3 -m unittest discover -s tests -p 'test_*.py' -v`: **4 pruebas aprobadas** sobre SQLite y archivos temporales exclusivamente. Cubren las utilidades locales y el comando de limpieza manual, incluyendo conservación de cuenta y backup, recuperación de fixtures, rechazo de rutas inseguras y corrupción. La limpieza manual cubre vaciado incondicional de fotos/frascos, uploads sin fila u ocultos, repetición con galería vacía y conservación exacta de usuarios/contraseña, sesiones, migraciones, configuración, otros archivos y backup; ejecuta SQLite y borrado reales y sustituye solo systemd.
- `bash scripts/package.sh`: aprobado. Tar con ejecutable, assets, vista raíz, unidades systemd, comando manual de limpieza y documentación operativa. Inspeccionado para comprobar que no incluye `.env`, SQLite, fotos privadas, fuentes Rust, `node_modules` ni cachés de compilación.
- `npm audit --omit=dev`: **0 vulnerabilidades**. La auditoría completa informa **5 moderadas de desarrollo** en la cadena de `@vue/test-utils` → `js-beautify`/`editorconfig`/`glob`/`minimatch`. No se han ocultado mediante overrides incompatibles; no forman parte del bundle ni del paquete de ejecución.

## Paquete y runtime reales

Se extrajo el tar en una base aislada, sin código fuente, migraciones externas ni `.env` de desarrollo. El binario usó `APP_BASE_PATH` distinto del cwd, entorno de producción, un `APP_KEY` efímero y una SQLite/cuenta de prueba independientes. Resultado del smoke ejecutado:

```text
PASS: isolated release package, embedded migrations, production Host/proxy, assets, CSRF, secure session, login, 3 concurrent uploads, SQLite/files, private downloads and logout
```

Se comprobaron las cinco migraciones embebidas, Host de producción y proxy confiable local simulando Caddy, CSS/JS HTTP 200, rechazo sin CSRF, login directo al dashboard y cookie Secure. Tres POST concurrentes crearon tres archivos/registros diferentes y un único frasco; se leyó el listado por Inertia con su versión de assets y se compararon bytes de las descargas con los archivos y SQLite. Tras logout el dashboard vuelve a pedir login. `/.env` y `/register` dan 404. `demo:user` no modifica una cuenta existente; `key:generate --show` funciona antes de configurar una clave válida.

`file target/release/cookie-jar` identifica ELF PIE x86-64 GNU/Linux dinámico. Binario de referencia de aproximadamente 49 MB y tar de aproximadamente 17 MB; puede variar al recompilar. `ldd` sobre glibc 2.41 de Debian 13 encuentra solo:

```text
libgcc_s.so.1
libm.so.6
libc.so.6
/lib64/ld-linux-x86-64.so.2
```

SQLite está bundled en la dependencia Rust; no requiere `libsqlite3.so` en este build. No se requiere OpenSSL dinámico, PHP, Node ni Rust para ejecutar el paquete. La utilidad `sqlite3` y Python 3 son herramientas operativas para backup/comprobación. El paquete **sí requiere** sus assets, manifest y `resources/views/app.html` junto al binario, más configuración y almacenamiento persistente creados por el operador. No se usa SSR ni servicio Node. Las fuentes de interfaz son del sistema, sin dependencia de un CDN de fuentes.

La unidad se comprobó con `systemd-analyze verify` sustituyendo únicamente las rutas de instalación por rutas existentes del fixture local; no se instaló ni arrancó la unidad de producción. `User=www-data` y `Group=www-data` se resuelven por nombre. El procedimiento de preparación se ejecutó con NSS y comandos de cuentas simulados: creación ausente, repetición idempotente, IDs no estándar conservados, grupo primario diferente permitido y rechazo de UID/GID privilegiado o shell de login. No se crearon/modificaron cuentas Unix reales.

## Navegador y orden de tarjetas

Chromium real abrió login, inició sesión, llegó directamente al dashboard y subió fotos mediante el input múltiple. CSS/JS y fotos cargaron; no se observaron errores JavaScript. Se inspeccionaron estados login, galería vacía/con fotos, drag-over, progreso circular, Guardando y error, además de una anchura estrecha de 390 píxeles CSS con dos columnas y sin overflow horizontal. Esto es Chromium con viewport estrecho, no una prueba en un teléfono ni en Safari. El drop múltiple se ejercitó con eventos `DragEvent` y `DataTransfer` construidos en el navegador, no un arrastre del explorador del sistema operativo: dos archivos atravesaron el handler real y crearon los registros 10 y 11, manteniendo el orden. El mensaje de drop siguió visible al desplazarse dentro de una galería larga.

Se limitó el **transporte real** de Chromium a 12 kB/s mediante CDP para observar dos peticiones concurrentes con progresos distintos (72 % y 61 %). No hay temporizadores que inventen progreso en la aplicación. Para capturar el estado Guardando se retrasó artificialmente la entrega de la respuesta al cliente en esa sesión de inspección; la aplicación no añade ese retraso. Se verificó la transición a URLs persistidas. En las dos tarjetas medidas, sus nodos siguieron conectados y sus rectángulos antes/después de completar fueron idénticos, incluidas alturas 235.375 y 543.1875 píxeles CSS. Los previews conservan ancho/alto natural al reemplazarse.

La identidad y el orden de selección se conservan durante la sesión, no se ordena por finalización. Los lotes nuevos van delante de los anteriores. **Tras una recarga completa** el orden vuelve a fecha e ID de guardado descendentes; no se ha añadido una columna de orden al esquema. Se grabaron interacciones de hover, selector/subida y eliminación de error con cursor real; las capturas y clips revisados se adjuntan al thread.

## Despliegue autorizado en la VM

Release `/srv/cookie-jar/releases/2026-12-02-01`, enlazada desde `/srv/cookie-jar/current`, en Debian 13 amd64 con glibc 2.41. Acceso mediante Tailscale SSH root a `100.90.216.32`; Caddy está en **otro equipo**, `10.0.2.4`, y conecta por LAN a `10.0.2.167:8000`. El dominio definitivo es **https://cookie-jar.jglz.io**, no el dominio propuesto inicialmente. Se instaló únicamente `sqlite3` como paquete adicional, sin actualizar otros paquetes ni instalar compiladores, PHP o Node en la VM.

- Se transfirió el tar y se verificó su SHA256 antes de extraer. El SHA256 del binario instalado coincide con `target/release/cookie-jar`: `ca9998b3c8a8cbf4ee2601dc96bae99df9da6be52e430a2aa73f4a1d40300a0e`.
- Configuración en `/etc/cookie-jar/app.env`, `root:www-data` 0640; clave generada en la VM, no reutilizada del orb. SQLite y fotos en `/srv/cookie-jar/shared/storage`, directorios 0700 y archivos 0600 de `www-data:www-data`. Se conservaron los IDs existentes de esa cuenta Unix.
- Cinco migraciones aplicadas, SQLite inicialmente nueva y galería vacía. Cuenta preparada mediante `demo:user`, sin copiar la base de desarrollo ni importar sus filas de fotos. No se guardó la contraseña en configuración, documentación o paquete.
- `systemd-analyze verify` aprobó ambas unidades reales instaladas. `cookie-jar` quedó `active` y `enabled`, como `www-data:www-data`, con reinicio automático y sandbox. Se reinició y se comprobaron integridad, cuenta y fotos persistentes. Esto no equivale a haber reiniciado toda la VM.
- `cookie-jar-firewall.service` carga una tabla nftables dedicada antes de la app. La sintaxis se validó en nftables 1.1.3 y se probó la reaplicación idempotente; no se vació el ruleset ni se tocaron cadenas de Tailscale. El listener es solo `10.0.2.167:8000`; las reglas permiten Caddy/local y rechazan otros orígenes a 8000. Se observaron contadores de tráfico real desde Caddy, no se hizo una prueba desde un segundo cliente LAN no autorizado.
- El primer comando de migración falló porque heredó `/root` como cwd. Se verificó el comportamiento en el código del framework y se corrigió ejecutándolo desde la release: **0.1.4 carga `.env` desde cwd; `APP_BASE_PATH` por sí solo no selecciona ese archivo**. La guía incluye ahora los `cd` necesarios; systemd ya usa `WorkingDirectory`.

El dominio devolvía inicialmente HTTP 200 sin cuerpo, incluso consultando directamente Caddy por LAN con SNI/Host correctos. El usuario corrigió el host en su Caddy. Después se verificó el flujo real Cloudflare→Caddy→VM, sin cambiar Caddy ni Cloudflare desde el orb:

```text
PASS: deployed production binary, assets, CSRF, private routes, login, Secure session, dashboard (3 photos) and logout
```

Chromium abrió el login público, inició sesión y llegó directamente al dashboard vacío. Se subieron dos imágenes mediante el input múltiple y una tercera mediante un `DragEvent`/`DataTransfer` sintético sobre el handler real de drop; esto no prueba arrastre desde el explorador del sistema operativo. Quedaron **tres fotos de verificación** en producción (IDs 1, 2, 3; la tercera repite la primera para probar drop), sin borrar ninguna. Tras recargar se observaron IDs `3, 2, 1`, imágenes decodificadas y ausencia de errores JS. Tras reiniciar systemd, la sesión y fotos siguieron funcionando. Se inspeccionaron capturas públicas de login, estado vacío y galería; a 390 píxeles CSS con DPR 2 se comprobaron dos columnas y `scrollWidth <= innerWidth`.

Los SHA256 de las fotos 1/3 y 2 coincidieron respectivamente con los archivos seleccionados y con los archivos privados de la VM. La descarga HTTPS de `/photos/3` dio 200, 125247 bytes, `Cache-Control: private, no-store` y `CF-Cache-Status: DYNAMIC`. Sin sesión, `/photos/1` y `/dashboard` dieron 302; `/register`, `/.env` y `/storage/app/database.sqlite`, 404. Se ejercitó logout en HTTP y en navegador. La comprobación HTTP pública usa `User-Agent: CookieJar-Deployment-Check/1.0`: con el User-Agent por defecto de Python se observó 403 en la ruta pública, mientras que el identificador propio y Chromium funcionaron; no se diagnosticó qué regla del proxy produjo ese rechazo ni se relajó ninguna protección.

Los archivos operativos y la documentación final se mantienen junto a la release. La rama de entrega es `migrar-a-rust`; el despliegue fue manual y autorizado. La publicación de código en Git y el despliegue de un binario son operaciones independientes: un push no actualiza por sí solo la VM.

### Limpieza normal posterior al despliegue

El usuario pidió eliminar las tres fotos de verificación. Se borraron solo los IDs 1/2/3 y sus archivos tras identificar sus hashes; se conservaron cuenta, frasco, configuración y respaldos. El smoke HTTPS posterior pasó con `dashboard (0 photos)`. Esa fue una limpieza puntual.

Después solicitó un comando manual recurrente, directo y sin comprobar relaciones, conservando el login. Se creó `bin/cookie-jar-clean-slate` y se instaló ejecutable `root:root` 0755 en la release, con enlace `/usr/local/bin/cookie-jar-clean-slate`. SHA256 local y remoto coincidentes; `bash -n` aprobado. El comando elimina únicamente `jar_images`, `jars` y el árbol de uploads de cookies, deteniendo/arrancando la app alrededor de la limpieza. La prueba aislada ejecutó el comando dos veces y aprobó; **no se ejecutó el nuevo comando sobre producción al instalarlo**, ni se borraron las fotos que el usuario pudiera haber subido después de la limpieza puntual.

El `AGENTS.md` de la raíz, incluido también en el paquete y en `/srv/cookie-jar/current/AGENTS.md`, enlaza únicamente las guías de deployment y verificación para que ohmypi encuentre la orientación operativa normal. La documentación de backups y restauración normal se conserva en `DEPLOYMENT.md`.

## Precompilación y límites pendientes

Están precompilados el proyecto y sus dependencias en `release` para `x86_64-unknown-linux-gnu`, además de assets de producción y el tar. Se conservan `target/`, la caché global de artefactos de Cargo en `~/.cargo/build/laravel-rust` (configurada por `.cargo/config.toml`), el registro Cargo y dependencias npm en este orb. No se ejecutó `cargo clean` ni se borraron esas cachés. El empaquetador solo reemplaza `target/package`, una copia desechable de distribución, no los artefactos de compilación.

Para futuras actualizaciones: incorporar cambios posteriores si los hay, ejecutar de nuevo pruebas/build y regenerar el tar/checksum. Cargo puede reutilizar dependencias si no cambian toolchain, flags, target o lockfile; no se promete duración. La caché pertenece a este orb: no es un artefacto versionado ni se garantiza su conservación si se elimina/reemplaza el orb. No se ha configurado un snapshot compartido ni un almacenamiento externo de caché.

Tailscale/OIDC quedó configurado por el usuario y se verificó el acceso del nodo efímero del orb. No se cambiaron políticas de la tailnet ni se solicitó un token de administración. El sujeto OIDC de un proyecto personal incluye `user:<owner-id>:project:<project-id>`, no un workspace ficticio. `TRUSTED_PROXIES=10.0.2.4` está configurado para Caddy.

Las pruebas locales con fixtures no sustituyen una restauración real de Snapshooter. La procedencia remota, integridad y capacidad de recuperar SQLite y fotos deben comprobarse sobre el backup elegido; estas verificaciones de la aplicación no certifican el trabajo externo de backup/restauración.

## Hooks de Amp orbs · 3 de diciembre de 2026

Comprobación independiente en un orb Debian 13 amd64 nuevo, sin Rust ni dependencias del
proyecto. No se accedió a la VM, Tailscale ni Snapshooter. Se añadieron `.agents/setup`,
`.agents/resume` y el pin `rust-toolchain.toml`; el README describe su contrato.

- Setup instaló Rust 1.100.1 con Clippy/rustfmt, los paquetes ausentes `pkg-config` y
  `sqlite3`, descargó los lockfiles y compiló los assets. La instalación inicial tardó
  **40,18 s**. Node **26.13.1** ya era compatible y se conservó; la rama alternativa que
  instala Node 24.11.0 no se ejercitó. La versión final limita Cargo al target nativo y
  prefiere la caché npm; dos ejecuciones posteriores tardaron **13,10 s** y **7,14 s**.
- Una shell nueva no interactiva de login con entorno mínimo encontró Rust/Cargo bajo
  `~/.cargo/bin`, Node/npm y SQLite; las versiones de Rust, Cargo, Clippy y rustfmt se
  comprobaron sin hacer `source` en la shell de prueba.
- `cargo test --locked --offline -j 2`: **4 pruebas HTTP aprobadas**, compilación inicial
  de aproximadamente **4 min 16 s**. Confirma que las dependencias descargadas bastan
  para compilar/probar sin red. Esa compilación se hizo como verificación, **no** dentro
  de setup; los snapshots futuros no prometen una caché Rust precompilada.
- `npm test`: **3 pruebas aprobadas**; `npm run build` aprobado en cada ejecución de setup.
  `python3 -m unittest discover -s tests -p 'test_*.py' -v`: **4 pruebas aprobadas**.
- Resume se ejecutó dos veces directamente: **0,03 s** y **0,02 s**. Un fixture aislado
  verificó además ejecución desde otro cwd, creación del `.env` ausente con modo **0600**,
  creación de carpetas y conservación byte por byte de configuración personalizada,
  SQLite con datos y una foto después de repetir el hook. No se crean claves ni usuarios.
- `bash -n .agents/setup .agents/resume` y `git diff --check`: aprobados. Ambos hooks tienen
  modo **0755**; `.amp/portals/` está ignorado.

Estas son ejecuciones locales de los hooks, **no** una publicación/restauración de snapshot
compartido ni un ciclo real de pausa/despertar de Amp. La configuración solo alcanza futuros
orbs cuando se incorpora a la rama base del proyecto; después falta iniciar un orb nuevo y
comprobar los logs del ciclo administrado por Amp. No se cambió la configuración compartida
del proyecto ni se eliminó ningún snapshot. Nada de esto acredita una restauración de
Snapshooter ni cambia el demo desplegado.

## Actualización a Laravel Rust 0.2.0 · 4 de diciembre de 2026 (UTC)

La comprobación partió de `main`, sincronizada con `origin/main` en
`0245d61b2f9b2a918fd2aed939028b87b827c193`: `Cargo.toml` fijaba `=0.1.4` y
`Cargo.lock` resolvía **0.1.4** desde crates.io. La
[API oficial de crates.io](https://crates.io/api/v1/crates/laravel-rust) publicaba
**0.2.0**, sin retirar, desde `2026-12-04T00:20:35Z`; también existían 0.1.5 y 0.1.6.
El [tag oficial v0.2.0](https://github.com/laravel/rust-framework/tree/v0.2.0)
coincide con la revisión declarada en el crate publicado. GitHub no tenía entradas
de Releases; se contrastaron el registro y los tags, no un anuncio de terceros.

Se actualizó el pin a `=0.2.0`, conservando `database-sqlite` y los features por defecto.
El lockfile solo cambia los 22 crates `laravel-rust*` de 0.1.4 a 0.2.0 y `multer`
de 3.1.0 a **4.0.0-rc.1**, versión exacta exigida por `laravel-rust-http` 0.2.0.
Rust mínimo sigue siendo 1.99; no se cambió el toolchain fijado en 1.100.1.

Se leyó completa la [guía incluida en `docs/upgrade.md` de 0.2.0](https://github.com/laravel/rust-framework/blob/v0.2.0/docs/upgrade.md),
que sí contiene las migraciones; el `UPGRADE.md` de la raíz solo tiene la introducción.
El único cambio de API aplicable fue trasladar `migrations!` al ámbito de módulo en
`src/lib.rs` y registrar `migrations()`. No se alteraron los archivos ni el esquema de
migraciones. Los cambios de lecturas sticky/réplicas, escala de Decimal e índice de
colas PostgreSQL no aplican a esta app. Los nuevos límites de claves JSON y errores
de validación no requieren configuración adicional para sus formularios actuales;
los flujos HTTP existentes siguen pasando.

Comprobaciones locales del workflow `.github/workflows/ci.yml`, en orb Debian 13 amd64
con Rust 1.100.1 y Cargo limitado a dos trabajos:

- `cargo fmt --all -- --check`: aprobado.
- `npm ci`: aprobado; `package-lock.json` sin cambios. Informa las mismas cinco
  vulnerabilidades moderadas ya documentadas en dependencias de desarrollo.
- `LARAVEL_BYPASS_ENV_CHECK=1 npm test`: **3 pruebas Vue aprobadas**.
- `npm run build`: aprobado, manifest y assets generados.
- `python3 -m unittest discover -s tests -p 'test_*.py' -v`: **4 pruebas aprobadas**.
- `cargo clippy --locked --all-targets -j 2 -- -D warnings`: aprobado, sin warnings.
- `CARGO_BUILD_JOBS=2 cargo test --locked`: **4 pruebas HTTP aprobadas**, incluidos
  autenticación, propiedad/descarga privada, subidas válidas e inválidas y esquema histórico.
- `CARGO_BUILD_JOBS=2 cargo build --locked`: aprobado.
- Adicionalmente, `cargo run --locked -- route:list`: aprobado; aparecen login,
  dashboard, subida/descarga privada y logout.
- `git diff --check`: aprobado.

Frontend se comprobó primero con Node 26.13.1 y después con **Node 24.23.0**, como la
serie configurada en CI; ambos pasaron. Esto ejecuta los comandos localmente, no un job
de GitHub Actions ni una réplica de Ubuntu 24.04. No se regeneró el paquete release,
no se accedió a la VM ni se desplegó 0.2.0. Las pruebas de producción y restauración
de secciones anteriores siguen siendo históricas y no acreditan esta actualización.

El README conserva enlaces al skill oficial `upgrading-laravel-rust` del starter
`laravel/rust`, tanto a la rama `0.x` como a la revisión consultada, para futuras
actualizaciones. A petición del usuario se descargaron los siete skills oficiales de
backend/framework y se incorporó el `AGENTS.md` de la última revisión de `0.x`
consultada (enlazada en el README), adaptando rutas y comandos a Vue/Cookie Jar y
conservando las instrucciones operativas existentes. El skill React/TypeScript/Vite
Plus `inertia-frontend` no corresponde a esta aplicación y no se importó.

Se conserva la estructura upstream: `docs-path.sh` permanece en
`.agents/skills/writing-laravel-rust-apps/scripts/`. Se deshizo la reubicación local
inicial del helper y `upgrading-laravel-rust` vuelve a coincidir íntegramente con
upstream. Los siete `SKILL.md` y el helper coinciden byte por byte con la revisión
oficial consultada. Se verificaron los enlaces locales de `AGENTS.md`, la sintaxis y
ejecución del helper (localiza `docs/upgrade.md` del crate 0.2.0 resuelto) y la carga
de los siete skills. No se creó una programación mensual desde este thread.

## Preparación de auto-deploy OIDC · 4 de diciembre de 2026 (UTC)

Se amplió `.github/workflows/ci.yml` y se implementó el helper de releases,
con [guía de confianza, activación y recuperación](AUTO_DEPLOY.md). No se contactó
la VM, no se cambió configuración de GitHub/Tailscale y no se ejecutó ningún deploy.
Cada push a `main` llama al CI existente, empaqueta solo si pasa y despliega después,
sin variable de activación ni aprobación manual por ejecución. Sigue sin incorporarse
el workflow a `main` remoto; antes deben configurarse OIDC, Tailscale, environment y VM.

Por petición posterior del propietario se simplificó a **SSH directo como root**:
sin cuenta dedicada, shell restringida ni sudoers. Se retiraron los ocho tests nuevos
del helper y la repetición de suites en deploy. Todo se consolidó en **un único
workflow `ci.yml`** con sus comprobaciones existentes en `checks`, `package` que
depende de `checks` y `deploy` que depende de `package`. Se dispara con push a cualquier
rama y con `pull_request` (también de forks). Se eliminó `deploy.yml` y no hay
`workflow_call`, `workflow_dispatch`, `pull_request_target` ni trigger de tags.
Empaquetado y deploy exigen ambos push, `refs/heads/main` y repo `iksaku/cookie-jar`;
un merge de PR cuenta como push a main, mientras otras ramas/forks solo ejecutan CI.

Validación local en el orb Debian 13 amd64:

- Workflow final aprobado por `actionlint` **1.7.12**, sintaxis Bash y Python válidas,
  `git diff --check` correcto. La transferencia real del workflow se ejecutó con
  Tailscale sustituido localmente: destino `root@IP`, comando sin sudo, JSON y
  SHA256 correctos; destino inválido rechazado antes de conectar.
- Antes de esta simplificación pasaron las suites existentes: 4 HTTP Rust, 3 Vue,
  Clippy y formato. La compilación release con Node **24.23.0** produjo un ELF x86-64
  sin bibliotecas ausentes. El tar arrancó localmente con datos desechables y pasó
  migraciones SQLite, integridad, `/up`, login y hashes HTTP de JS/CSS. No son
  comprobaciones sobre la base real ni sobre la conexión root de la VM.
- El reempaquetado de payload idéntico conservó el SHA256, pero recompilar varió el
  binario; no se determinó su origen y no se afirma reproducibilidad bit a bit.
- Se contrastaron por API los IDs/claims OIDC del repo, SHAs de actions y manifest
  amd64 de Rust **1.100.1**. El cliente Tailscale **1.104.4** pasó checksum y se usó
  solo para `version`/`ssh --help`, sin unir nodos. No se ejecutó el contenedor Docker
  ni un job GitHub real.

Pendientes: autorización y configuración del entorno/OIDC/tailnet, instalar el helper,
validar SSH root y health HTTPS desde la VM y limpieza del nodo efímero en un run
autorizado. No hay evidencia nueva de producción ni restauración de Snapshooter.
Los requisitos y límites de rollback están en AUTO_DEPLOY.md; nada está activado.

### Simplificación a Bash y direcciones configurables

El helper y el paso de transferencia se reescribieron en Bash: `jq` para JSON,
`sha256sum` para el paquete, `sqlite3 .backup` para SQLite y `curl`/`cmp` para health
y contenido exacto de assets. No requieren Python para desplegar; se conservan las
pruebas Python operativas preexistentes en CI. `DEPLOY_HOST` sigue siendo la IP
Tailscale del environment y `DEPLOY_HEALTH_URL` permite cambiar la dirección interna
sin editar código. Debe instalarse la nueva revisión del helper antes de usarla.

Pasaron `bash -n`, ShellCheck 0.10.0, actionlint 1.7.12, las cuatro pruebas operativas
existentes y `git diff --check`. La validación desechable ejecutó recepción y apply
con tar/SQLite/curl reales, HTTP local y systemd/migración sustituidos: entrega correcta,
fallos de backup/migración/arranque/health local y público, SHA obsoleto antes de tocar
el servicio y después del backup, bloqueo de recuperación, intento viejo, checksum y
metadata inválidos, y archivo con symlink. Se comprobó recuperación previa a migrar,
servicio detenido después de migrar, conservación de datos y limpieza de staging.
También pasó backup con datos confirmados aún en WAL y extracción del tar real de
la aplicación con permisos y allowlist. El paso exacto del workflow pasó con IP/URL
distintas y rechazó destinos fuera de Tailscale y URLs no admitidas.

No se probaron nuevas unidades systemd ni deploy en la VM real. El CI de push/PR
de la versión Python publicada pasó; esta validación Bash es local y no implica un
despliegue ni cambios de configuración de producción.

## SSR V8 integrado · 4 de diciembre de 2026

La fuente 0.2.0 incorpora ahora SSR Vue/Inertia en V8 158.0.0 dentro del ejecutable
Rust. Esta sección actualiza el contrato de compilación/runtime; las secciones sobre
la VM siguen siendo históricas. **No se accedió a producción, no se desplegó esta
versión y no se comprobó una restauración real de Snapshooter.**

`npm run build` genera navegador y renderer SSR antes de compilar Rust. El renderer
queda embebido; el paquete no necesita `bootstrap/ssr`, Node, fuentes ni `node_modules`
en runtime. CI compila ambos bundles antes de las pruebas. Se eliminaron
`examples/v8-ssr/`, sus lockfiles/fixtures/endpoint de fallos y el servicio del POC.
El gateway usa el contrato publicado de Inertia 0.1.1, sin parches del framework.

Suite completa ejecutada en el orb Debian 13 amd64, Rust 1.100.1 y Node 26.13.1
(CI conserva Node 24; no se ejecutó un job remoto):

- `npm run build`: aprobado; manifest/assets de navegador y renderer IIFE con todas
  sus dependencias. Los polyfills de URL/Blob/File/FormData solo entran en SSR.
- `cargo fmt --all -- --check`, `cargo clippy --locked --all-targets -- -D warnings`
  y `cargo build --locked`: aprobados.
- `cargo test --locked`: **8 pruebas HTTP aprobadas**. Las cuatro anteriores ejecutan
  ahora SSR; las nuevas cubren Login/Error completos, JSON Inertia con versión de
  assets, escape de `</script>`, props de dos usuarios en peticiones concurrentes,
  desactivación de SSR, fallo del renderer y recuperación de la siguiente página.
  El flujo de fotos comprueba también el HTML renderizado y su orden.
- `LARAVEL_BYPASS_ENV_CHECK=1 npm test`: **8 pruebas Vue aprobadas**: las tres de
  subidas existentes y cinco de hidratación/montaje (Login, Dashboard vacío/con foto,
  Error y Login CSR). Se comparan identidades de nodos, no solo HTML equivalente.
  Como control negativo se forzó temporalmente `createApp` siempre: fallaron las
  cuatro pruebas SSR y pasó únicamente CSR; después se restauró la hidratación.
- `python3 -m unittest discover -s tests -p 'test_*.py' -v`: **4 pruebas aprobadas**.
- `git diff --check`: aprobado. `npm ci` conserva las cinco vulnerabilidades
  moderadas de desarrollo ya documentadas; no se aplicaron overrides.

Se inyectaron además bundles temporales, no incluidos en la fuente ni el paquete:
un bucle infinito activó CSR y la siguiente página recuperó SSR (**2,23 s** para todo
el caso HTTP); una promesa pendiente (**0,20 s**) y `require("node:fs")` (**0,22 s**)
también devolvieron CSR y recuperaron SSR. Se restauró el bundle original antes de
repetir la suite completa. No hay rutas de fallo ni datos del POC en la app.

Chromium real comprobó el HTML con scripts bloqueados y después cargó el bundle
real: Login, Dashboard vacío/con foto y Error conservaron exactamente los nodos
originales al hidratar. Se ejercitaron login, subida a SQLite/disco, imagen privada
decodificada, recarga, logout, rechazo del dashboard sin sesión y navegación del
`Link` del error sin recargar el documento. No aparecieron errores JavaScript ni
warnings de hidratación. Las capturas y la grabación con puntero real están adjuntas
al thread. Esto es Chromium, no Safari ni un teléfono real.

Un proceso de control del mismo paquete con `INERTIA_SSR=false` devolvió el root
vacío esperado; Chromium montó el login, envió credenciales inválidas, mostró el
error devuelto por Rust y vació la contraseña. No hubo errores JavaScript. Ese
proceso de control se detuvo después de la prueba.

`bash scripts/package.sh` generó un ELF Linux amd64 de aproximadamente **106 MiB** y
un tar de **33 MiB**. `ldd` sigue mostrando solo libgcc_s, libm, libc y el loader GNU;
V8 y el renderer están enlazados/embebidos. Se extrajo el tar y se ejecutó sin fuentes,
sin bundle SSR externo y con SQLite/cuenta/archivos independientes, en modo producción
detrás del proxy HTTPS del portal del orb (confiando solo en loopback). El smoke HTTP
aprobó assets, SSR, CSRF/login, dos subidas concurrentes, hashes exactos de descargas
privadas, rechazo anónimo, JSON Inertia y ocho peticiones SSR concurrentes. No es una
prueba de la unidad systemd ni del dominio/VM de producción.

Una ejecución Vue durante la compilación release excedió el límite inicial de cinco
segundos y contaminó el caso siguiente con su montaje pendiente. Las pruebas de
hidratación tienen ahora un límite explícito de quince segundos, sin relajar las
aserciones; la suite completa posterior pasó. La compactación inicial del video agotó
la memoria del orb al competir con release; se cerró Chromium y se codificó el video
con un solo hilo, conservando la grabación original. Ninguno de esos intentos fallidos
se presenta como una validación aprobada.

Límites: un hilo SSR, cola de ocho, isolate nuevo por render y espera de dos segundos;
la saturación o los errores vuelven a CSR. No hay APIs Node ni event loop de I/O.
V8 ejecuta solo código compilado de confianza y comparte proceso con Rust: no hay
cuota de heap, recuperación frente a OOM/fallo nativo ni aislamiento de proceso.
SSR no sustituye JavaScript para formularios/subidas ni modifica el conjunto de datos
que hay que respaldar. `INERTIA_SSR=false` permite volver a CSR tras reiniciar.

## Preparación Sockudo · 7 de diciembre de 2026

Se importaron mediante `download_thread_changes` los trece archivos del PoC real de
[este thread](https://ampcode.com/threads/T-01a242ee-6fdb-7580-b8fa-248170fa2e8b),
captura `cap_01a24ee6bded76458f79e9898d715e5e`, sobre `origin/main`
`a4f7ccdd55d8472200dead6b9037eeda15aeeabc`. La diferencia posterior al punto de
partida del PoC era el `APP_NAME` fijado en `src/testing.rs`, que se conservó.
Esto es preparación local sin commit/push, acceso a la VM, cambios de Caddy/GitHub/
tailnet, activación ni despliegue de producción. Los resultados del PoC original
siguen separados en SOCKUDO_POC.md.

- `npm ci`, `npm run build`, `cargo build --locked -j 2`, `cargo fmt --all -- --check`
  y `cargo clippy --locked --all-targets -j 2 -- -D warnings`: aprobados en el orb
  Debian 13 amd64 con Rust 1.100.1 y Node 26.13.1. CI sigue usando Node 24.
- `cargo test --locked -j 2`: **10 pruebas aprobadas**, seis de flujos/launcher y
  cuatro SSR. Incluyen privacidad/propiedad, evento vacío/exclusión de socket,
  autorización del canal y el nuevo contrato CLI: producción bloqueada sin opt-in,
  modo discard sin proceso y entorno mínimo/credenciales correctas al hacer exec,
  sin heredar un secreto ajeno ni publicarlo en el mensaje de rechazo.
- `LARAVEL_BYPASS_ENV_CHECK=1 npm test`: **8 pruebas Vue aprobadas**, incluidos
  progreso, mezcla éxito/error, carrera listas/subida sin duplicación e hidratación.
- `python3 -m unittest discover -s tests -p 'test_*.py' -v`: **5 pruebas aprobadas**.
  El nuevo test ejecuta checksum/tar/instalación/enlace reales en un árbol temporal;
  sustituye privilegios/NSS, red, ldd y systemd. Cubre repetición, descarga corrupta,
  biblioteca ausente sin cambiar el enlace/unidades activos y binario cacheado alterado.
- `bash -n`, ShellCheck 0.10.0 sobre instalador/helper/empaquetador y
  `git diff --check`: aprobados. La licencia MIT incluida coincide byte por byte con
  upstream v5.3.0. La auditoría de producción tiene cero vulnerabilidades; permanecen
  las cinco moderadas de desarrollo documentadas, sin overrides.
- `CARGO_BUILD_JOBS=2 bash scripts/package.sh`: aprobado, ejecutable optimizado y
  tar reales. Se extrajo en otra base aislada y se comprobaron bytes exactos de
  instalador/unidades/licencia, modo 0755, assets y ausencia de `.env`, SQLite,
  fotos, fuentes y `node_modules`. Ese ELF ejecutó las cinco migraciones embebidas
  y rechazó `sockudo:start` en producción sin opt-in, con configuración dummy válida.
  `ldd` resolvió solo libgcc_s, libm, libc y el loader GNU. El smoke systemd/HTTP/
  navegador descrito abajo usó el binario debug de la misma fuente; sobre el tar
  optimizado se probaron migraciones/guard, no se repitió todo el smoke de sockets.

Además se ejecutó el **instalador con el release oficial real** descargado por HTTPS,
dos veces, cambiando solo los destinos a un árbol desechable y omitiendo su
`daemon-reload`. Ambos SHA256 coincidieron; `ldd` resolvió todas las bibliotecas.
Los archivos quedaron root:root 0755 y el `--version` se ejecutó realmente como
`www-data:www-data`, sin sustituir runuser, NSS, checksum, tar ni install.

Se arrancaron después unidades **systemd reales**, con nombres y rutas desechables,
las mismas restricciones `ProtectHome`, `ProtectSystem`, `NoNewPrivileges`,
`PrivateTmp`, `ReadWritePaths`, usuario/grupo, reinicios y timeouts. Un bind mount
del fixture bajo `/run` permitió conservar `ProtectHome=true`. Solo la unidad de
firewall se sustituyó por un no-op para no tocar la red activa del orb.
`systemd-analyze verify` aprobó las unidades; el proceso principal observado fue
`sockudo`, no un wrapper esperando. El entorno fue `APP_ENV=production`, opt-in
explícito y credenciales dummy exclusivas del fixture; SQLite/fotos/cuenta/sesión
independientes, sin leer ni copiar secretos de producción.

El smoke de protocolo/HTTP con esos procesos aprobó login real, SSR sin secret en
HTML, firma de canal privado y recepción de `PhotoSaved` con payload vacío después
de subir. Probó rechazo de otro canal/visitante anónimo y Origin ajeno, descargas
autenticadas con bytes exactos y `private, no-store`, y redirección anónima. Con
Sockudo realmente detenido una subida siguió devolviendo 200 y bytes persistidos;
al arrancarlo volvió a aceptar conexiones. Reiniciar la app cambió el PID Sockudo;
detenerla llevó también Sockudo a `inactive`, y arrancarla levantó ambos conservando
sesión/fotos. La propagación `PartOf` drena asíncronamente: `systemctl stop` de la
app puede terminar mientras Sockudo aún está `deactivating`; se esperó su cierre
antes de dar por terminado el caso. No se hizo una migración incompatible ni se
simuló una restauración de backup. Los logs inspeccionados no contenían el secret
dummy y sí la advertencia upstream sobre memoria en producción.

Un caso adicional cambió `current` a otra release y después volvió a la anterior,
deteniendo explícitamente ambas unidades entre cambios. Se comprobó el ejecutable
real del PID HTTP en cada release, Sockudo activo desde el path estable, `/up` 200,
filas de fotos idénticas y hashes SHA256 de todos los archivos sin cambios. Ambas
releases usaban el mismo build/esquema: prueba selección/lifecycle y rollback de
código compatible, no una actualización entre versiones de Sockudo ni rollback
de migraciones. Al terminar se retiraron servicios, enlaces de unidades y mount
desechables del orb; no se dejaron listeners de prueba.

El primer smoke esperaba erróneamente `connection_established` para un Origin
rechazado, y otro comprobó `inactive` sin esperar el drenado; se corrigieron las
expectativas y pasó la repetición completa. No se presentan esos intentos como
fallos de producción ni se relajó el rechazo de Origin.

Chromium real abrió dos pestañas de la misma cuenta contra esos servicios. La
observadora mostró cinco fotos decodificadas; una subida por el input real de la
otra pestaña llevó ambas a seis. Se comprobaron seis tarjetas, imágenes decodificadas
y un marcador JavaScript que permaneció en el documento observador: no fue una
recarga completa. No hubo errores JavaScript. Esto comprueba DOM/interacción del
PoC integrado, no cambia el diseño visual ni acredita Safari o WSS de producción.

**Firewall:** nftables 1.1.3 validó el cuerpo completo de las reglas nuevas 8000/8080
en un namespace de red desechable. El check del archivo completo falla en el kernel
6.1 del orb porque no soporta el comando `destroy` ya existente; no se eliminó esa
defensa ni se aplicó el filtro a la red activa. Revalidar el archivo íntegro sobre el
kernel Debian 13 de destino antes de activar. Esta prueba tampoco verifica rechazo
desde otro equipo LAN, Caddy real, CDN, HTTPS/WSS ni reinicio de toda la VM.

Pendiente de decisión antes de activar: aceptar notificaciones volátiles de un único
nodo pese a la advertencia de upstream, o diseñar backends persistentes; decidir si
la LAN Caddy→VM es confiable o usar Tailscale/TLS interno. Después requiere autorización
separada para instalar dependencias/unidades/firewall/helper, configurar credenciales
y proxy y desplegar. No hay garantía de entrega durable ni revocación inmediata de
sockets en dispositivos remotos. El procedimiento y rollback de ejecutable/config
se documentan en DEPLOYMENT.md; el rollback de SQLite sigue siendo una decisión de
recuperación distinta. Ninguna prueba aquí acredita restauración de Snapshooter.

## SDK oficial Sockudo · 8 de diciembre de 2026

Se registró `sockudo_laravel::SockudoServiceProvider` del SDK oficial 0.2.0,
fijado por Git al commit `59273366f71c853d528a64678ef3a6059a1c7309`, junto con
`sockudo-http` 2.2.0 de la misma revisión. La consulta a la API e índice sparse de
crates.io devolvió 404 para `sockudo-laravel-rust`; no se usó una dependencia flotante.
El lockfile añade 46 identidades de paquetes sin retirar ni cambiar versiones de
las anteriores. Antes de integrarlo pasaron sus ocho tests y dos ejemplos de
documentación en un árbol aislado con Laravel 0.2.0.

El SDK registra la conexión `sockudo` usando el transporte Pusher compatible del
framework. Se conservan Echo, eventos vacíos, exclusión del socket emisor y auth
por propietario; no se activan V2 ni tokens de capacidad. El launcher obtiene las
credenciales del `SockudoConfig` del SDK; el bind pasa a `SOCKUDO_LISTEN_HOST/PORT`.
El endpoint publisher y la dirección pública siguen separados. DEPLOYMENT.md
documenta cómo cambiar los nombres del PoC y restaurarlos junto con un rollback
de código. No se reescribió configuración existente.

Validación local en el orb, sin acceder a la VM ni modificar Caddy/CDN:

- `npm run build`, `cargo build --locked -j 2`, formato y Clippy con
  `--locked --all-targets -D warnings`: aprobados.
- `cargo test --locked -j 2`: diez pruebas aprobadas. Se extendieron los casos
  existentes de launcher y auth: endpoint publisher distinto del bind y del
  navegador, credenciales del SDK, publicación firmada al endpoint configurado,
  evento vacío/exclusión del socket y ausencia del secret en HTML/props.
  El transporte HTTP del publisher se sustituye por el fake del framework en ese
  caso, no por un fake de broadcasting.
- Ocho pruebas Vue y cinco pruebas operativas Python aprobadas, sin cambiar el
  frontend ni el instalador. Las dos licencias SDK se conservan en
  SOCKUDO_SDK_LICENSES.md, incluido por el empaquetador y la allowlist de docs.
- `CARGO_BUILD_JOBS=2 bash scripts/package.sh`: aprobado. Se extrajo el tar
  optimizado sin fuentes/datos, se compararon instalador/unidades/licencias SDK
  y se ejecutaron las cinco migraciones y el guard de producción con la conexión
  `sockudo`. `ldd` resolvió solo libgcc_s, libm, libc y el loader GNU, sin nuevas
  bibliotecas dinámicas para Cookie Jar. El smoke de sockets/navegador de abajo
  usa debug; no se presenta como un smoke completo del tar optimizado.
- Se repitió el instalador oficial verificado dos veces en otro árbol desechable,
  con propiedad root real y `--version` como www-data. Solo cambian los destinos
  y se omite el daemon-reload del instalador. Se arrancaron unidades systemd
  desechables con las restricciones originales, configuración production/opt-in,
  cuenta, SQLite y fotos independientes. El firewall se sustituye por un no-op;
  no se aplicaron reglas a la red activa del orb.
- El smoke real HTTP/WebSocket contra Sockudo 5.3.0 aprobó suscripción privada,
  publicación después de subir, rechazo de otro canal/anónimo y Origin ajeno,
  payload vacío y bytes exactos de descarga privada. Una subida durante el corte
  real de Sockudo devolvió 200 y persistió la foto. También pasaron reinicio,
  stop/start con PartOf y conservación de sesión/fotos. Este smoke usa el binario
  debug con el SDK fijado, no el antiguo binario del PoC.
- Otro proceso desechable usó `SOCKUDO_TIMEOUT=10` y un publisher TCP que recibió
  el evento pero nunca respondió. La subida devolvió 200 en **1029 ms**, por el
  límite externo de un segundo; la descarga posterior conservó los bytes exactos.
  Esto ejercita un transporte bloqueado, además del rechazo inmediato por puerto
  cerrado del caso de outage.
- Chromium abrió dos pestañas autenticadas. La observadora pasó de dos a tres
  fotos únicas y decodificadas al subir en la otra, con un marcador JavaScript
  intacto: no hubo recarga del documento. Con Sockudo detenido la otra pestaña
  guardó la cuarta foto y la observadora siguió en tres; al arrancar Sockudo llegó
  a cuatro, conservando el marcador y sin duplicados. Los registros de red
  muestran auth privada, subida HTTP y recarga parcial Inertia con 200.

Se retiraron las unidades/enlaces y el mount desechables; no quedaron listeners
de las pruebas. No se instalaron servicios permanentes en el orb.

No se probó Protocol V2, una actualización del ejecutable servidor, WSS del dominio
real, carga ni restauración de backups. Siguen pendientes las decisiones sobre
memoria en producción y confianza de la LAN descritas arriba. No se hizo push,
deploy ni cambios de settings compartidos o del host vivo.

### Primer auto-deploy en un host sin Sockudo

En un namespace desechable de Debian 13 amd64, el paso Bash del workflow envió
los archivos de control con `git archive` y el tar optimizado por separado. El
receptor ejecutó el instalador con la unidad HTTP anterior, sin Sockudo previo
ni variables de live. Un tar de Sockudo corrupto abortó antes de llamar a
`systemctl stop`. Con el tar oficial, `www-data` ejecutó `/usr/local/bin/sockudo
--version` (5.3.0). Las migraciones y la copia SQLite fueron reales; la fila y
el archivo de foto de prueba sobrevivieron, y la unidad HTTP y `app.env` no
cambiaron. Un segundo deploy reutilizó el binario sin descargarlo. La unidad
Sockudo quedó deshabilitada; `systemctl --root` creó la dependencia correcta
solo al habilitarla explícitamente en otra raíz de prueba.

En este ensayo se simularon SSH, respuestas de GitHub y health HTTP, `daemon-reload`
y supervisión systemd. Las bibliotecas ya estaban instaladas; la prueba operativa
cubre con dobles la llamada a apt cuando falta una. No verifica la salida HTTPS
de la VM, disponibilidad de mirrors, WSS público ni un restore de producción.

## Eliminación individual de fotos · 8 de diciembre de 2026

Implementación Rust/Vue sobre `origin/main` en
`cf22d79458827ee7570bd12b106b04171a69bbc9`, sin incorporar el ensayo Go.
No se accedió a producción ni se desplegó. El servidor, SQLite, cuentas y archivos
de esta comprobación son desechables dentro del orb; Sockudo es el release real
5.3.0, descargado y contrastado con el checksum del instalador existente.

- Chromium ejercitó el input de subida real, «Eliminar», confirmación, Cancelar,
  Escape, fallo de almacenamiento y reintento correcto. Cancelar/Escape conservaron
  las dos filas y sus archivos. El fallo dejó contador 2 y diálogo abierto; el
  reintento mostró éxito, contador 1 y conservó la foto vecina.
- Otra pestaña retiró también una tarjeta subida en esa misma pestaña observadora.
  El contador pasó de 2 a 1 y un marcador JavaScript siguió intacto: no hubo recarga
  completa. Con Sockudo detenido, se pudo subir y eliminar otra foto recién guardada.
  La observadora conservó su estado anterior durante el corte y llegó a contador 0
  al reconectar, sin perder el marcador.
- Un publisher TCP que aceptaba conexiones sin responder provocó una notificación
  fallida; `DELETE` devolvió 200 en **1,02 s**, pese a `SOCKUDO_TIMEOUT=10`.
  SQLite y el archivo ya estaban eliminados. Se inspeccionó el estado real
  «Eliminando…» y después el estado vacío.
- HTTP real rechazó otra cuenta con 404, una petición anónima con 401 y una petición
  cross-site sin token con 419. Filas y bytes permanecieron intactos. Los DELETE
  permitidos del cliente HTTP enviaron el token de la cookie XSRF, sin saltarse CSRF.
- Una carpeta sin permiso de escritura produjo 500 y rollback de la fila, sin
  cambiar bytes. Una clave foránea SQLite diferida provocó un fallo real al hacer
  commit: se restauraron fila y bytes originales, y el reintento posterior pasó.
  Se comprobó el hash de una foto vecina antes/después.
- Se eliminó una foto desechable del disco `public` histórico conservando otra fila
  y archivo del disco `local` con la misma clave. Las pruebas HTTP cubren además
  archivos ausentes, rutas inseguras, referencias compartidas, carpetas de otra
  cuenta, fotos históricas sin propietario y ausencia de notificaciones en fallos.
- Se inspeccionaron capturas de galería, confirmación, error, petición pendiente,
  éxito y última foto eliminada, más una grabación con puntero real de cancelación,
  error y reintento. A 390 píxeles CSS, galería y confirmación no tienen overflow;
  el diálogo centra sus acciones y enfoca Cancelar. Es Chromium, no un teléfono real.

Pasaron build frontend/SSR, build Rust, once pruebas Rust, nueve Vue, cinco pruebas
operativas Python, Clippy y formato. Las evidencias visuales están en el thread de
la implementación. No se recompiló un paquete release ni se probó WSS público.
SQLite y disco no forman una transacción durable conjunta: la recuperación de un
fallo de commit conserva los bytes en memoria y no garantiza recuperación frente
a kill/OOM/corte de energía ni ante un fallo adicional al restaurar el archivo.
