# Sockudo · prototipo local

La evidencia de este documento corresponde al PoC original. La preparación posterior
de host, el path estable, las unidades, el guard con opt-in explícito fuera de local y
el proxy propuesto están en [DEPLOYMENT.md](DEPLOYMENT.md#sockudo-instalación-fijada-y-activación-separada).
Esos cambios siguen sin desplegarse; las comprobaciones nuevas se registran aparte
en VERIFICATION.md. Las limitaciones de privacidad/revocación y entrega de abajo
siguen vigentes. El arranque siguiente usa ahora el SDK oficial fijado; la sección
de evidencia conserva los resultados históricos del PoC original.

Este POC usa **dos ejecutables y dos procesos**: Cookie Jar HTTP y Sockudo 5.3.0.
`cookie-jar sockudo:start` carga la configuración Laravel y hace `exec` del segundo
ejecutable en Linux. No arranca HTTP, no crea un archivo de credenciales Sockudo,
no necesita Redis ni un worker. El launcher original exigía `APP_ENV=local` y
usaba backends volátiles. La preparación actual permite otros entornos
solo con el opt-in documentado en DEPLOYMENT.md y añade paquete/unidades sin
activar Caddy ni producción.

## Arranque

Instala npm y compila como describe el README. Para Linux x86-64 GNU, descarga el
binario oficial fijado y verifica el hash del release consultado:

```sh
mkdir -p .amp/in/orb-backup/sockudo
gh release download v5.3.0 --repo sockudo/sockudo \
  -p sockudo-v5.3.0-x86_64-unknown-linux-gnu.tgz \
  -D .amp/in/orb-backup/sockudo
printf '%s  %s\n' \
  cf815ea065659b352f09532a8e4049cda19089202a8ff7ae996558d7d965e9e5 \
  .amp/in/orb-backup/sockudo/sockudo-v5.3.0-x86_64-unknown-linux-gnu.tgz | sha256sum -c -
tar -xzf .amp/in/orb-backup/sockudo/sockudo-v5.3.0-x86_64-unknown-linux-gnu.tgz \
  -C .amp/in/orb-backup/sockudo
npm ci
npm run build
cargo build --locked
```

En el `.env` local existente, conserva `APP_KEY` y tus datos. Usa los valores de
Sockudo de `.env.example`, cambia `BROADCAST_CONNECTION=sockudo` y apunta
`SOCKUDO_BINARY` a la ruta absoluta del ejecutable extraído. Las credenciales
`cookie-jar-local*` son **dummy**, nunca para producción. El modo por defecto
`discard` mantiene el dashboard sin conexiones WebSocket.

Arranca `target/debug/cookie-jar serve` y, en otra terminal,
`target/debug/cookie-jar sockudo:start`, desde la raíz del proyecto. En un orb usa
servicios supervisados en vez de procesos sueltos:

```sh
amp orb service start photos --command 'target/debug/cookie-jar serve' --port 8000
amp orb service start sockudo --command 'target/debug/cookie-jar sockudo:start' --port 8080
```

El publisher SDK usa `SOCKUDO_HOST/PORT/SCHEME`; el listener usa
`SOCKUDO_LISTEN_HOST/PORT`;
el navegador usa `SOCKUDO_PUBLIC_HOST/PORT/TLS`. Son direcciones independientes.
Para un navegador fuera del orb usa un único portal HTTPS con un gateway local
que envíe los upgrades `/app/` a Sockudo y el resto del HTTP a Cookie Jar. Dos
portales distintos rechazaron el WebSocket con Origin cruzado (403); ambos
funcionaron con el mismo origen. Configura `APP_URL` y
`SOCKUDO_PUBLIC_HOST/PORT/TLS` para ese portal antes de reiniciar HTTP. El gateway
temporal de esta revisión vive solo en `.amp/in/orb-backup/preview-proxy.mjs`;
es infraestructura de preview del orb, no un tercer ejecutable de la aplicación.
No publiques el listener con estas credenciales dummy en infraestructura compartida.

## Contrato

- `/broadcasting/auth` autoriza `private-users.{id}.photos` solo al propietario
  autenticado. Un login válido de otro usuario no basta. Las fotos siguen siendo
  bytes HTTP privados; el evento `PhotoSaved` tiene payload vacío.
- La subida conserva `useHttp`, progreso, `Guardando` y respuesta JSON de éxito.
  Se publica después de SQLite/disco, con exclusión del `X-Socket-ID` emisor.
  Un fallo de notificación no revierte la foto ni hace fallar la subida; la espera
  de notificación tiene un límite de un segundo.
- `photos` es un prop lazy/live de Inertia. Los eventos recargan solo ese prop;
  el contador se deriva de la lista. Una suscripción confirmada vuelve a consultar
  SQLite, también cuando la primera conexión ocurre después de una interrupción.
  Inertia pausa sus recargas live mientras una pestaña está oculta y recupera al
  volver a verla; no hay polling periódico.
- Las listas nuevas no se presentan mientras haya respuestas de subidas locales
  pendientes. Las tarjetas locales completadas sí se actualizan inmediatamente.
  Al terminar el lote se aplica la última lista y se deduplican sus IDs. Esto
  retrasa las novedades de otras pestañas hasta que termina el lote local.
- Salir abandona las suscripciones y desconecta el socket. Una señal localStorage
  lleva las otras pestañas del mismo origen al login y desconecta sus sockets.
  Volver a entrar con otra cuenta usa su canal y una galería nueva.

## Verificación local · 4 diciembre 2026

Rama `poc/sockudo-live-photos`, creada desde `origin/main` recién obtenido en
`b1f4c3e8dfd032524a530f6ac32a15a096d511e9`. SQLite y cuenta de prueba independientes
de los datos de desarrollo existentes. Sockudo GNU 5.3.0 verificado por SHA-256,
lanzado por el comando compilado: systemd ve directamente su PID, sin wrapper hijo.

Chromium real con Rust, SQLite/disco, Sockudo y el bundle Vue de producción:

- Dos pestañas de la misma cuenta: HTTP 200, `X-Socket-ID` real, ningún auto-evento
  en la emisora; la receptora recibe `PhotoSaved`, hace una recarga parcial `photos`
  y muestra la misma foto decodificada y el contador correcto.
- Progreso real limitado mediante CDP: 30% visible, contador anterior conservado;
  `Guardando` después de transmitir, éxito solo después de la respuesta.
- Orden evento→respuesta forzado retrasando el callback HTTP 8 s y omitiendo el
  socket ID solo en la instrumentación: evento y recarga completados mientras
  sigue `Guardando`, cinco tarjetas y contador 4; respuesta final, cinco IDs únicos
  y contador 5. Orden respuesta→evento forzado retrasando el callback WebSocket
  9 s: siete tarjetas/IDs antes y después, sin duplicación.
- Dos archivos por pestaña simultáneamente: cuatro POST 200, ambas llegan a once
  tarjetas/IDs únicos y conservan los nodos de las tarjetas locales. No hay POST
  cancelados por recargas Inertia.
- Sockudo realmente detenido: subida HTTP 200 en 43 ms, observadora permanece en
  catorce. Dos fotos guardadas durante el corte; al arrancar el mismo launcher,
  la observadora confirma su segunda suscripción y llega a dieciséis sin recargar
  el documento. Una pestaña abierta durante el corte confirma su primera
  suscripción y también llega a dieciséis.
- Anónimo y otro propietario: autorización HTTP 403; descarga de otro usuario
  404; firma de suscripción falsificada rechazada por Sockudo con código 4009.
  Logout real: ambos sockets cerrados (eventos CDP), ambas pestañas en login y
  autorización posterior 403. Login con la otra cuenta: cero fotos y únicamente
  `private-users.2.photos`, sin acceso al canal anterior.
- La prueba Vue de la carrera falla al quitar temporalmente el bloqueo de listas:
  esperaba cuatro tarjetas y obtuvo siete. Restaurado el código antes de compilar.
- Control con `BROADCAST_CONNECTION=discard`: subida y galería correctas, cero
  conexiones WebSocket. Repetido con live habilitado tras recompilar.
- Portal HTTPS del orb con WSS del mismo origen: dos pestañas de la segunda
  cuenta, subida HTTP correcta, un evento en la observadora, recarga parcial
  `photos` HTTP 200, contador de tres a cuatro y cuatro imágenes decodificadas.
- `npm run build`, `cargo build --locked`, `cargo test --locked` (nueve pruebas
  HTTP/SSR), `LARAVEL_BYPASS_ENV_CHECK=1 npm test` (ocho Vue), cuatro pruebas
  operativas Python, Clippy con `-D warnings`, formato y `git diff --check` aprobados.

Las capturas y el clip son del uploader (progreso/Guardando/éxito); una captura
aparte muestra la observadora. El video del contenido no muestra las pestañas del
Chrome ni demuestra por sí solo el cambio de pestaña. La imagen de ruido es un
PNG de prueba grande para medir progreso, no una foto dañada.

Se descartaron intentos de instrumentación que retrasaban `onloadend` en lugar de
`onload`, un parseo incorrecto de resultados async y una sesión de navegador
restaurada por cambio de configuración. Las afirmaciones anteriores corresponden
a las repeticiones con aserciones aprobadas, no a esos intentos.

## Lo que no demuestra

Es un POC local Linux/Chromium, no un despliegue ni una prueba de Safari, carga,
multi-nodo, TLS/proxy de producción, empaquetado/licencias del bundle final o
restauración de backups. No hay cola durable ni entrega garantizada: SQLite es la
verdad y la reconexión repara eventos perdidos. Una conexión estable que pierda un
único publish no se reconcilia hasta otra invalidación, nueva suscripción o recarga.

La señal de logout cubre pestañas del mismo origen, no dispositivos remotos ni
revocación inmediata de autorizaciones ya firmadas. Sesiones expiradas se rechazan
al volver a autorizar/solicitar fotos, pero un socket ya autorizado no se revalida
continuamente. Los eventos no contienen fotos, IDs ni datos del propietario.
Producción requeriría decidir revocación, fiabilidad, límites y distribución de
Sockudo antes de habilitar nada. No se ha hecho commit, push ni deploy.
