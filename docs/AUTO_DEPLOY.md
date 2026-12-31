# Auto-deploy después de CI

Los pushes a cualquier rama y los PR (incluidos los de forks) ejecutan CI si al menos
un archivo queda fuera de `paths-ignore` en `.github/workflows/ci.yml`. El propio workflow
siempre activa CI. Los cambios a `docs/*.md`, `AGENTS.md` y `.env.example` llegan a la VM
con el siguiente despliegue, sin activarlo por sí solos. Solo los pushes a `main` de
`iksaku/cookie-jar`, directos o por merge de PR, continúan con **empaquetado → deploy**
si CI pasa. Todo está en un único workflow, `.github/workflows/ci.yml`, con jobs
`checks`, `package` y `deploy`, sin llamadas a otros workflows ni trigger manual.
Los PR y forks nunca empaquetan ni despliegan. Se usa `pull_request`, no
`pull_request_target`, sin secretos ni OIDC en CI; GitHub puede exigir aprobación
para ejecutar workflows de colaboradores externos según sus políticas de forks.
No hay interruptor de auto-deploy, aprobación manual por ejecución, `workflow_dispatch`
ni uso de identidad de Amp. Los pushes de tags tampoco disparan el workflow.
Este PR no instala nada en la VM ni cambia settings de GitHub o de la tailnet.

## Identidad oficial sin secretos duraderos

Se elige **Tailscale GitHub Action v4 + workload identity federation de GitHub +
Tailscale SSH**. La acción oficial intercambia un JWT firmado por GitHub por acceso
temporal y crea un nodo efímero; su post-action hace logout al terminar incluso con
fallos normales. Si desaparece el runner, Tailscale elimina el nodo por inactividad
(normalmente 30–60 minutos, no una garantía de borrado instantáneo). No se persiste
estado ni se conceden scopes de administración/borrado de dispositivos para limpiar.

`TS_CLIENT_ID` y `TS_AUDIENCE` **no son secretos**. No se necesita auth key reutilizable,
client secret OAuth, clave SSH, PAT ni API key de Tailscale en GitHub. El único token
GitHub es el `GITHUB_TOKEN` temporal provisto por Actions. El issuer de Amp, sus
sujetos OIDC y el tag `tag:ampcode-cookie-jar` no autorizan al runner de GitHub.

Alternativas descartadas:

- OAuth client secret/auth key: soportados oficialmente, pero añaden credenciales
  duraderas, rotación y riesgo de fuga sin aportar nada aquí.
- Intercambio OIDC manual con curl o un broker externo: duplica validación/limpieza
  que ya resuelve la acción oficial; más código e integraciones.
- OpenSSH con clave privada o CA propia: innecesarios mientras la VM ya ofrece
  Tailscale SSH. `tailscale ssh` verifica estrictamente las host keys distribuidas
  por el control plane; no usamos `ssh-keyscan`, TOFU ni `StrictHostKeyChecking=no`.

Se usan seis actions distintas: checkout, setup-node, cache y upload/download-artifact
de GitHub, y la de Tailscale, todas fijadas a SHA completo. La caché existente solo
se usa en `checks`, no en el paquete de producción. No hay action SSH/SCP, servicio
de secretos ni action de Rust.
CI y build solo tienen `contents: read`; únicamente el job `deploy`
recibe además `id-token: write`. No necesita `contents: write`,
`packages: write`, `actions: write` ni `deployments: write` explícitos.

## Configurar GitHub y la confianza OIDC, solo con autorización

1. Proteger `main` y revisar cambios de workflow/helper/migraciones. Por decisión del
   propietario, el runner conecta **directamente como root**, sin cuenta adicional,
   shell restringida ni sudoers. Esto concede administración completa de esa VM al
   workflow autorizado, no solo acceso a la aplicación. OIDC no reduce ese privilegio;
   restringe quién puede obtenerlo. Revisar quién edita workflows/variables y aprueba.
2. Crear el environment **`production`** y limitar deployment branches a **solo `main`**,
   sin tags ni required reviewers o timers: el despliegue solicitado es automático
   después de CI. La revisión de código se realiza antes de incorporar a `main`.
3. En Tailscale → Settings → Trust credentials → OpenID Connect crear una identidad
   **nueva y dedicada**. Issuer: `https://token.actions.githubusercontent.com`.
   Scope único **Auth Keys → Write** (`auth_keys`), restringido exactamente al tag
   `tag:cookie-jar-ci`, nunca `tag:cookie-jar-vm` ni `tag:ampcode-cookie-jar`.
4. Subject exacto para la configuración consultada:
   `repo:iksaku/cookie-jar:environment:production`. Añadir **todas** estas custom
   claim rules, con coincidencia exacta, sin comodines:

   | Claim | Valor |
   | --- | --- |
   | `repository` | `iksaku/cookie-jar` |
   | `repository_id` | `592941514` |
   | `repository_owner_id` | `4632429` |
   | `ref` | `refs/heads/main` |
   | `event_name` | `push` |
   | `workflow_ref` | `iksaku/cookie-jar/.github/workflows/ci.yml@refs/heads/main` |
   | `runner_environment` | `github-hosted` |

   El 4 de diciembre de 2026 la API de GitHub devolvió `use_default: true`,
   `use_immutable_subject: false`, `sub_claim_prefix: repo:iksaku/cookie-jar`.
   **Revalidar antes de activar**, especialmente tras renombrar/transferir el repo.
   En modo inmutable el subject incorpora IDs:
   `repo:iksaku@4632429/cookie-jar@592941514:environment:production`.
   No cambies esa configuración para hacer coincidir esta guía: adapta la confianza
   al subject realmente configurado. No imprimas un JWT ni lo pegues en un chat.
   Cuando hay environment, el subject no incluye la rama: la regla `ref` y la
   protección del entorno son necesarias. No usar `job_workflow_ref`, exclusivo
   de reusable workflows, para este workflow directo.
5. Copiar el Client ID y Audience generados (normalmente `api.tailscale.com/<ID>`)
   a variables del environment.

| Ubicación | Variable | Valor |
| --- | --- | --- |
| `production` variable | `TS_CLIENT_ID` | Client ID federado nuevo |
| `production` variable | `TS_AUDIENCE` | Audience exacta generada por Tailscale |
| `production` variable | `DEPLOY_HOST` | `100.90.216.32`, reconfirmar identidad de esa VM |
| `production` variable | `DEPLOY_HEALTH_URL` | `http://10.0.2.167:8000`, dirección interna donde escucha la app, sin `/` final |

No hay secrets nuevos que configurar. `APP_KEY`, contraseña y resto de configuración
permanecen exclusivamente en `/etc/cookie-jar/app.env`/almacenamiento de producción.
El destino SSH y el health interno se leen de estas variables en cada run. Al migrar
de VM, actualizar ambas direcciones sin editar el helper ni el workflow; aprovisionar
el nuevo host, migrar los datos y actualizar Caddy/DNS y tags también sigue siendo necesario.
El health interno es distinto de la IP Tailscale porque la app escucha en la LAN,
no en la interfaz Tailscale. Se exige una URL `http://IPv4:puerto` sin ruta.

## Política de tailnet a revisar, no a aplicar automáticamente

Fragmentos a **integrar** en la política existente por un administrador, nunca sustituir
el archivo completo ni alterar el acceso del orb. Las reglas son aditivas: retirar o
acotar cualquier regla previa amplia que también conceda acceso al nuevo tag. Limitar
el tag de destino a esta VM, no a una flota de servidores.

```json
{
  "tagOwners": {
    "tag:cookie-jar-ci": ["autogroup:admin"]
  },
  "grants": [
    {"src": ["tag:cookie-jar-ci"], "dst": ["tag:cookie-jar-vm"], "ip": ["tcp:22"]}
  ],
  "ssh": [
    {"action": "accept", "src": ["tag:cookie-jar-ci"], "dst": ["tag:cookie-jar-vm"], "users": ["root"]}
  ],
  "tests": [
    {"src": "tag:cookie-jar-ci", "accept": ["tag:cookie-jar-vm:22"], "deny": ["tag:cookie-jar-vm:8000"]}
  ],
  "sshTests": [
    {"src": "tag:cookie-jar-ci", "dst": ["tag:cookie-jar-vm"], "accept": ["root"], "deny": ["www-data"]}
  ]
}
```

Mantener el `tagOwners` existente de la VM; el cliente CI no debe poder asignárselo.
Las conexiones tag→tag necesitan `accept`, no un check interactivo. No dar acceso
a `autogroup:nonroot`, puerto 8000, subred LAN ni otros dispositivos. Revisar
las pruebas con el validador oficial de políticas antes de guardar. Confirmar que
Tailscale SSH sigue habilitado en la VM; no ejecutar `tailscale up --reset` ni
reautenticarla como efecto colateral del alta de CI.

## Aprovisionar la VM una vez, después de autorizar

Revisar primero [DEPLOYMENT.md](DEPLOYMENT.md). Se usa la cuenta root existente,
pero una identidad Tailscale nueva de GitHub, no las credenciales del orb. No se
crean usuarios ni reglas sudoers y la aplicación sigue como `www-data:www-data`.
El administrador conserva su canal de recuperación. El job `deploy` extrae del
árbol Git del SHA probado cuatro archivos: helper, instalador Sockudo, licencia y
unidad Sockudo. Los transfiere por SSH a un directorio nuevo y privado bajo
`/usr/local/libexec/cookie-jar/gh-<run_id>-<attempt>/`. Usa ese helper también
para el hijo de systemd. No necesita que el helper antiguo conozca Sockudo ni lo
sobrescribe. Conservar los archivos del intento mientras esté en curso.

El helper Bash coordina releases, backup, migración y health; **no restringe al runner root**.
Recibe JSON y tar por stdin, valida SHA256/tamaño/rutas y rechaza enlaces/dispositivos.
El tar instala runtime/documentación, no helper, unidades ni firewall. Conserva la
utilidad administrativa de limpieza de la release previa para mantener su enlace.

**Primer deploy sin Sockudo:** con el lock adquirido y el paquete y SHA de `main`
validados, el helper ejecuta el instalador del directorio de control **antes de
detener HTTP**. Instala bibliotecas Debian ausentes, verifica los dos hashes de
Sockudo 5.3.0, comprueba que www-data puede ejecutarlo e instala su unidad. Un
fallo aquí no cambia `current` ni inicia backup/migración. No se ejecuta código
privilegiado del tar de aplicación. En deploys posteriores verifica la copia
instalada. El aprovisionamiento persiste aunque luego falle el deploy de la app.

Esto prepara el host sin abrir 8080 ni escribir credenciales o habilitar la
unidad. Sin configuración live, la galería sigue por HTTP. Para **activar** WSS,
seguir [DEPLOYMENT.md](DEPLOYMENT.md): revisar/aplicar el firewall, configurar
Caddy `/app/*`, credenciales privadas y opt-in de memoria, y habilitar la unidad.
`Wants`/`PartOf` acompañan el stop/start de la app al cambiar `current`. Si
`cookie-jar-sockudo` está habilitado, health exige su proceso activo además del HTTP
y assets; el handshake WSS, auth privada y recepción de eventos requieren el smoke
de dos pestañas posterior. Sin habilitar esa unidad no hay garantía de health live.
Con `discard` el launcher termina sin proceso, por lo que también debe deshabilitarse
la unidad al desactivar live. El fallo post-migración detiene ambos por `PartOf`;
no hay rollback automático del servidor Sockudo ni de la configuración compartida.

Verificar que la SQLite activa es exactamente
`/srv/cookie-jar/shared/storage/app/database.sqlite`, que las fotos están dentro de
ese `storage`, que no hay symlinks ni otros escritores a esos datos, y que `current`
es enlace a una release existente root-owned. No cambia identidad/permisos de
`www-data`, APP_KEY, cuenta, contraseña ni fotos. No inicializa/seedea una nueva base.
La VM necesita Bash, `jq`, `sqlite3`, `curl`, GNU tar/coreutils, `flock` (util-linux),
`ca-certificates` y systemd, con acceso HTTPS saliente a `api.github.com` y al dominio
público. No necesita Python, compiladores, Node ni token GitHub para desplegar.
Instalar las dependencias faltantes por el canal administrativo antes del primer run;
la preparación manual de DEPLOYMENT.md incluye los paquetes necesarios.
La consulta sin token a GitHub depende de su límite público: falla cerrado si no
puede comprobar `main`. Si el repo deja de ser público, rediseñar esa comprobación;
no introducir un PAT silenciosamente.

## Build repetible y transacción de entrega

El job compila en la imagen oficial Rust **1.100.1 sobre Debian 13 amd64**, fijada al
digest de su manifest amd64; no compila en Ubuntu para adivinar compatibilidad de
glibc. Node **24.23.0**, `Cargo.lock`, `package-lock.json` y actions también están
fijados. Usa `scripts/package.sh`, sin otra definición de assets/vista ni SSR.
En el único workflow `ci.yml`, las pruebas están en el job `checks`:
`package` depende de `checks` y `deploy` depende de `package`. Si CI falla o se cancela,
no hay empaquetado ni despliegue. Ambos jobs además exigen evento `push`, ref
`refs/heads/main` y repositorio `iksaku/cookie-jar`; las demás ramas/forks solo hacen CI.
No se duplican suites ni se añadieron tests. Revisa `ldd` y falla
si falta una biblioteca. No usa `target-cpu=native` ni cachés de PR.

El tar normaliza orden, propietario, timestamps y cabecera gzip. Esto hace repetible
el empaquetado de un payload idéntico, **no promete builds bit-a-bit idénticos**:
el compilador puede incorporar rutas/metadatos. El digest del contenedor y lockfiles fijan la plataforma
y dependencias de aplicación; registrar cualquier actualización de pins en revisión.
La validación local confirmó esta distinción: recompilar produjo binarios con hashes
distintos; reempaquetar el mismo payload sí conservó exactamente el SHA256 del tar.
No se ha determinado el origen de la variación del binario ni se presenta como
reproducibilidad bit a bit verificada.
El artefacto GitHub se conserva siete días y viaja entre jobs del **mismo run**, no
se descarga de un run ajeno ni se publica como release pública. En este repo público,
no considerarlo un almacén confidencial: nunca contiene configuración o datos privados.

La entrega privada transmite el paquete por stdin de `tailscale ssh root@IP`
al helper del intento, sin sudo. Tras verificar el tar, el helper
lanza una unidad systemd independiente del SSH y toma `flock`. Cancelar un workflow o
perder conexión ya no mata una migración en curso; revisar journald/estado antes de
reintentar, porque un timeout del runner no prueba que el servidor haya abortado.

Antes de tocar el servicio comprueba que el SHA sigue en `main`, el contador de run/
attempt no retrocede y no hay bloqueo de recuperación. GitHub separa concurrency por
rama: en `main` no cancela ejecuciones activas; en otras ramas reemplaza CI obsoleto.
El orden de pendientes no es una garantía, por eso hay defensas
también en la VM. Revalida `main` tras preparar la release y tras el backup. Si un push
sin cambios relevantes adelanta `main` antes de una validación del SHA, puede detener
el despliegue anterior sin iniciar otro. El siguiente push que active CI incluirá esos cambios.
Un push que llega **después** del último check no cancela la transacción ya iniciada.
Una entrega antigua nunca reemplaza a otra de contador más reciente.

Con la app detenida, copia `storage` a un conjunto privado nuevo en
`backup-staging/gh-<run>-<attempt>-<sha>/storage`, usando `sqlite3 .backup` (API de backup de SQLite)
en vez de copiar la base activa/WAL. Valida `PRAGMA integrity_check` y solo entonces
marca `READY`. Base y fotos corresponden a la misma pausa sin otros escritores.
Es un punto de recuperación local, **no un backup externo ni prueba de Snapshooter**.
La copia ocupa disco y alarga la pausa según crezcan las fotos: dimensionar la ventana
y verificar un backup externo recuperable antes de activar. No borra backups/releases
automáticamente; definir retención manual supervisada, monitorizar disco y conservar
la release previa y el último conjunto válido. No tocar `shared` durante la limpieza.

Las migraciones embebidas corren con cwd y `APP_BASE_PATH` de la release nueva,
`www-data:www-data`, sandbox systemd, límite de cinco minutos y terminación del cgroup.
No se ejecutan scripts de instalación del paquete. Se cambia `current` atómicamente
y se arranca la unidad ya instalada. Se prueba servicio activo, `/up`, login y contenido
exacto de JS/CSS de la release, tanto en `DEPLOY_HEALTH_URL` con Host correcto como por HTTPS público.
Hay doce intentos con cinco segundos entre fallos y timeout HTTP por petición;
Cloudflare/Caddy deben permitir el User-Agent documentado, sin desactivar seguridad.
Las pruebas autenticadas se ejecutan en CI con fixtures, no con la contraseña real.

## Rollback y recuperación: los datos no se restauran solos

- **Antes de migrar:** un fallo de backup o SHA obsoleto reanuda la release anterior,
  sin cambiar `current` ni la base. Un paquete inválido ni siquiera detiene la app.
- **Desde que empiezan migraciones:** se persiste `deploy-blocked`. Si falla una
  migración, arranque o health check, se detiene el servicio, se vuelve el enlace al
  binario anterior y **no se arranca** contra un esquema posiblemente incompatible.
  El bloqueo impide el siguiente auto-deploy. No se ejecuta `migrate:rollback`,
  `migrate:fresh` ni una restauración de SQLite/fotos.
- El operador inspecciona `journalctl -u cookie-jar-deploy-<run>-<attempt>`,
  `deployment.json`, el marcador y el conjunto `READY`. La salida de migración no
  se publica en Actions ni journald para evitar filtraciones; diagnosticar mediante
  un procedimiento administrativo controlado si falla.
- Si acredita que el código previo es compatible con el esquema/datos actuales,
  puede autorizar su arranque sin restaurar datos. Si no, preferir un fix-forward
  revisado o **autorizar explícitamente** restaurar el conjunto completo SQLite+fotos
  siguiendo DEPLOYMENT.md, acordando pérdida de escrituras posteriores. El candidato
  pudo aceptar peticiones durante los health checks; no asumir pérdida cero.
- Solo después de resolver la incidencia y verificar el estado, el administrador
  retira `deploy-blocked` y reintenta el run vigente (attempt mayor) o hace un nuevo
  push. No retirar el watermark para forzar releases viejas. Un rollback de código
  deseado debe ser un nuevo commit en `main`, con compatibilidad revisada.
- Un reinicio de VM, SIGKILL o intervención administrativa durante mantenimiento
  requiere revisión manual. El marcador evita nuevos auto-deploys, pero **no es un
  inhibidor de boot de la unidad existente**. No prometer recuperación automática
  ante cortes de energía ni restauración probada de Snapshooter.

## Activación pendiente

- [ ] Revisar/aceptar la pausa de backup y la política de fallo cerrado tras migraciones.
- [ ] Confirmar backup externo recuperable, disco/retención, rutas y ausencia de otros escritores.
- [ ] Autorizar separadamente cambios de VM, confianza/política Tailscale y settings GitHub.
- [ ] Confirmar acceso root solo a la VM prevista y salida a GitHub Releases y a los repositorios Debian si faltan bibliotecas.
- [ ] Crear/proteger `production`, configurar confianza OIDC y las cuatro variables del entorno.
- [ ] Autorizar incorporar el código revisado a `main`: **ese push ya puede desplegar**
      si la configuración está lista y CI pasa; no existe un segundo interruptor.
- [ ] Comprobar health, journald, fotos/cuenta y desaparición del nodo efímero del primer run.

No usar cancelaciones a mitad de una migración como mecanismo de rollback. El
[deploy previo](https://github.com/iksaku/cookie-jar/actions/runs/47428409002)
pasó con el helper anterior; no verifica el nuevo aprovisionamiento en la VM.

## Fuentes oficiales consultadas

Consultadas el 4 de diciembre de 2026; revalidar al activar o actualizar pins:

- [GitHub OIDC: issuer, claims, subject de environment/inmutable y permisos](https://docs.github.com/en/actions/reference/security/oidc).
- [GitHub: deployments, environments, aprobaciones y concurrency](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/control-deployments).
- [Tailscale: GitHub Action y recomendación OIDC](https://tailscale.com/docs/integrations/github/github-action).
- [Tailscale: federación, custom claim rules, scopes y audiencia](https://tailscale.com/docs/features/workload-identity-federation).
- [Tailscale: nodos efímeros y limpieza](https://tailscale.com/docs/features/ephemeral-nodes).
- [Tailscale SSH: autorización tag→tag y distribución de host keys](https://tailscale.com/docs/features/tailscale-ssh).
- [Implementación oficial de `tailscale ssh`, verificación estricta](https://github.com/tailscale/tailscale/blob/main/cmd/tailscale/cli/ssh.go).
- [Sintaxis oficial de grants, tests y sshTests](https://tailscale.com/docs/reference/syntax/policy-file).
- [Acción oficial fijada y post-action de logout](https://github.com/tailscale/github-action/tree/064b10558093f38325e838ddea35486bdc6b1d5c).
