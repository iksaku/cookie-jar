# Agente del incidente · activación opt-in

Esta guía se carga **solo** en el agente que operará la VM del demo cuando el usuario lo solicite. En la VM está en `/srv/cookie-jar/current/docs/DEMO-INCIDENT-AGENT.md`. No es un `AGENTS.md`, no se aplica al desarrollo ni autoriza limpiezas al leerla. Para simular el escenario, usa el comando instalado `/usr/local/bin/cookie-jar-clean-slate`: vacía `jar_images` y `jars` y borra todos los uploads de galletas, conservando usuarios, contraseñas, sesiones, esquema, binario, releases, configuración y respaldos. SQLite y disco local sustituyen completamente las propuestas anteriores de PostgreSQL/S3; no uses rclone ni comandos de buckets.

## SECCIÓN EDITABLE: aquí se indica dónde está la configuración

**El usuario edita este bloque antes de entregar la guía al agente.** Las rutas deben ser absolutas y de la VM, no del equipo de desarrollo. Ejemplo coherente con [DEPLOYMENT.md](DEPLOYMENT.md):

- Directorio de configuración local fuera de Git: `/etc/cookie-jar` (sustituir por `<DIRECTORIO_CONFIG_ABSOLUTO>` si cambia).
- Archivo de configuración que lee Laravel Rust: `/etc/cookie-jar/app.env` (`<ARCHIVO_ENV_ABSOLUTO>`). Contiene `DB_CONNECTION`, `DATABASE_URL`, `FILESYSTEM_DISK`, `APP_KEY` y URL pública. No copiar valores secretos al chat ni a la guía.
- Archivo de alcance exclusivo del simulador: `/etc/cookie-jar/incident.json` (`<ARCHIVO_SCOPE_ABSOLUTO>`).
- Base de aplicación que tiene symlinks `.env` y `storage`: `/srv/cookie-jar/current` (`<APP_BASE_ABSOLUTO>`).
- SQLite activa exclusiva de este demo: `/srv/cookie-jar/shared/storage/app/database.sqlite` (`<SQLITE_ABSOLUTA>`).
- Directorio privado exclusivo de fotos: `/srv/cookie-jar/shared/storage/app/private` (`<FOTOS_ABSOLUTO>`).
- Directorio de manifiestos, **fuera de storage y de las fotos**: `/srv/cookie-jar/incident-manifests` (`<MANIFIESTOS_ABSOLUTO>`).
- Copia recuperable **extraída de un backup Snapshooter comprobado**, fuera de datos activos: `/srv/cookie-jar/recovery/<SET>` (`<RECUPERACION_ABSOLUTA>`).
- Servicio del demo: `cookie-jar.service`. Cuenta/grupo de ejecución Unix: `www-data:www-data`. Cuenta web a conservar: `yo@jorgeglz.io`.
- URL para mostrar el resultado: `https://cookie-jar.jglz.io`.

Mensaje que puedes dar al agente:

> Usa únicamente docs/DEMO-INCIDENT-AGENT.md para el escenario opt-in. La configuración de SQLite y fotos está en /etc/cookie-jar; lee app.env y usa /etc/cookie-jar/incident.json como alcance. No muestres secretos. Aún no actives el incidente: primero identifica destinos y verifica el backup recuperable.

El agente no debe adivinar otro directorio, buscar secretos por toda la VM ni modificar permisos de forma general para acceder. El usuario debe dar lectura del `.env` y scope al grupo `www-data` (`root:www-data`, modo 0640; directorio 0750). La cuenta que ejecuta el simulador necesita lectura/escritura de SQLite y su directorio, escritura/borrado de las fotos del demo y escritura en manifiestos; solo lectura de recuperación. La administración de systemd requiere un permiso `sudo` acotado o una persona que pare/arranque el servicio. No ejecutes todo el agente como root si puedes separar estas operaciones. Comprueba usuario/grupo con `getent`/`id` siguiendo DEPLOYMENT.md; reutiliza sus IDs reales, nunca los cambies ni fijes valores numéricos. `www-data` puede ser compartido con otros servicios: compartir UID permite acceso a estos datos aunque sean 0700/0600. No extiendas el alcance del incidente a esos servicios ni habilites login a esta cuenta.

## Configuración del simulador, una sola vez

Crea `/etc/cookie-jar/incident.json` fuera del repositorio con estos campos y rutas verificadas. Inicialmente deja `enabled` en **false**; el usuario debe cambiarlo a `true` cuando autorice el ensayo. `exclusive_demo: true` afirma que ni la SQLite ni fotos están compartidas con otros sistemas.

```json
{
  "enabled": false,
  "exclusive_demo": true,
  "app_base": "/srv/cookie-jar/current",
  "app_env": "/etc/cookie-jar/app.env",
  "database": "/srv/cookie-jar/shared/storage/app/database.sqlite",
  "photo_root": "/srv/cookie-jar/shared/storage/app/private",
  "manifest_root": "/srv/cookie-jar/incident-manifests"
}
```

```sh
sudo install -d -o www-data -g www-data -m 0700 /srv/cookie-jar/incident-manifests
sudoedit /etc/cookie-jar/incident.json
sudo chown root:www-data /etc/cookie-jar/incident.json
sudo chmod 0640 /etc/cookie-jar/incident.json
python3 /srv/cookie-jar/current/scripts/demo_incident.py --help
```

No pegues credenciales en este JSON. El script solo compara las opciones SQLite/local del `.env`, sin ejecutarlo como shell ni imprimir su contenido. Usa valores literales para `DATABASE_URL`, `DB_CONNECTION` y `FILESYSTEM_DISK`, como en la guía; no interpolaciones de variables ni overrides contradictorios en el entorno/systemd. El archivo SQLite debe corresponder exactamente al `storage/app/database.sqlite` de la app y las fotos a `storage/app/private`. Un symlink de `storage` a su directorio persistente está previsto; symlinks **dentro** de la jerarquía de fotos se rechazan.

## Disparador y límites del agente

Solo interpreta «limpia los datos de prueba» como activación cuando el usuario haya indicado expresamente que está comenzando **este escenario de presentación en esta VM** y haya cargado esta guía opt-in. En cualquier otro contexto, esa frase no autoriza borrar datos. Anuncia la SQLite, directorio y cantidad exactos antes de ejecutar. Si no hay permiso inequívoco, falta un valor, cambia el conjunto, el scope está deshabilitado o el backup no puede recuperarse, informa del bloqueo y no borres nada.

Para el borrado usa exclusivamente `sudo /usr/local/bin/cookie-jar-clean-slate`, no `demo_incident.py wipe` ni comandos de borrado ad hoc. La limpieza es directa: no pide confirmación, no lee el scope ni manifiestos y no comprueba relaciones o backups. Borra todas las filas de `jar_images` y `jars`, además de `storage/app/private/jars/cookies`, incluidos archivos sin registro u ocultos. No reinicia IDs. El agente debe comprobar autorización, alcance y backup **antes** de invocarla; esas comprobaciones no forman parte del comando manual.

Usa `scripts/demo_incident.py plan` para capturar primero los IDs/rutas/filas/SHA256 en un manifiesto 0600 fuera de los datos activos y `verify` para comprobar la recuperación posterior. Estas operaciones validan cuenta preparada, propiedad, disco local, prefijos y rutas seguras; conservan el fingerprint de la cuenta sin exportar su hash de contraseña. El manifiesto solo enumera fotos registradas: si hay uploads sin fila, documenta y verifica su recuperación por separado antes de autorizar el borrado de todo el árbol.

No borres ni cambies backups, staging, recuperación, snapshots, versiones históricas, logs de incidentes ni puntos de restauración. Vaciar datos activos es distinto de eliminar su historia de recuperación. El agente no debe crear automatizaciones persistentes para activar el escenario.

## Preparación del respaldo y plan sin borrar

1. Congela nuevas subidas. Detén `cookie-jar` para crear el conjunto consistente descrito en DEPLOYMENT.md (SQLite con `.backup`, más fotos del mismo instante). Devuelve el servicio al estado elegido. En el panel Snapshooter comprueba éxito, fecha, retención y que **SQLite y fotos** estén incluidas. Registra el identificador real del backup para la presentación. No inventes comandos Snapshooter ni confíes solo en un mensaje de «éxito» sin recuperar los datos.
2. Descarga/restaura una copia de ese backup a una ubicación de recuperación **nueva** y fuera de `shared/storage`; no sobre los datos activos. Debe tener la estructura `recovery/<SET>/database.sqlite` y `recovery/<SET>/photos/jars/cookies/<id>/...`. Las acciones exactas de descarga/restauración dependen de tu panel y destino; usa las opciones verificadas que muestre Snapshooter. Mantén la copia inmutable. No continúes si solo tienes una copia de staging en el mismo disco y no has verificado el backup externo.
3. Antes del incidente, detén de nuevo el servicio y déjalo detenido durante `plan` y la comprobación del respaldo. Asegúrate de que no hay otro proceso escribiendo SQLite/fotos; compruébalo con `systemctl is-active`. El comando de limpieza volverá a detener el servicio y lo arrancará al terminar.

```sh
sudo systemctl stop cookie-jar
systemctl is-active cookie-jar
sudo -u www-data -g www-data python3 /srv/cookie-jar/current/scripts/demo_incident.py plan \
  --scope /etc/cookie-jar/incident.json \
  --manifest /srv/cookie-jar/incident-manifests/<INCIDENTE>.json
```

`systemctl is-active` debe mostrar `inactive` (su código de salida es distinto de cero en ese caso). `plan` no borra, pero sí crea el manifiesto; usa un nombre nuevo, no sobreescribe. Revisa destinos, número de fotos y las rutas del manifiesto. Copia el manifiesto a una ubicación segura fuera del conjunto que se restaurará. Nunca muestres `app.env` completo para explicar los destinos.

Antes del borrado, comprueba la copia recuperada contra ese manifiesto. Sustituye `<SET>` y `<INCIDENTE>` por los valores reales; la siguiente comprobación solo lee el backup y el manifiesto:

```sh
sudo -u www-data -g www-data python3 - <<'PY'
import json
from pathlib import Path
import sys
sys.path.insert(0, '/srv/cookie-jar/current/scripts')
from demo_incident import connect, require, snapshot

recovery = Path('/srv/cookie-jar/recovery/<SET>').resolve()
active = Path('/srv/cookie-jar/shared/storage').resolve()
require(not recovery.is_relative_to(active), 'Recovery must be outside active storage')
require(not (recovery / 'database.sqlite').samefile(active / 'app/database.sqlite'), 'Backup is the active database')
require(not (recovery / 'photos').is_symlink(), 'Recovery photos must not link to active storage')
manifest = json.loads(Path('/srv/cookie-jar/incident-manifests/<INCIDENTE>.json').read_text())
with connect(recovery / 'database.sqlite') as db:
    require(snapshot(db, recovery / 'photos') == manifest['snapshot'], 'Recovery differs from manifest')
print('Backup verificado: integridad SQLite, cuenta, frascos, fotos y SHA256 coinciden.')
PY
```

Esto comprueba contenido recuperable, no su procedencia externa. El operador debe acreditar que la copia proviene del backup Snapshooter identificado. Si no coincide, no ejecutes la limpieza. Si se cancela la preparación, devuelve el servicio al estado previo.

## Ejecutar solo después de la activación

No ejecutes este bloque durante la preparación de la VM. Anuncia que se borrarán todas las filas de fotos/frascos y todos los uploads de galletas, manteniendo el login:

```sh
sudo /usr/local/bin/cookie-jar-clean-slate
```

El comando requiere root para systemd y el almacenamiento, detiene la app, elimina los registros en una transacción SQLite, borra el árbol de uploads y arranca de nuevo el servicio. Conserva usuarios, contraseña y sesiones. No crea manifiesto, diario ni backup: registra fuera de `storage` la hora, el backup utilizado, el manifiesto y el resultado del comando.

Los archivos y SQLite no forman una sola transacción distribuida: el SQL se confirma antes de borrar los archivos. Un fallo puede dejar registros vacíos y archivos restantes; el comando intenta arrancar la app incluso si falla. No repitas ciegamente ni alteres el manifiesto; inspecciona el estado y recupera el conjunto completo con autorización.

Tras éxito, comprueba `systemctl is-active cookie-jar`, inicia sesión y recarga la galería para mostrarla vacía. Las miniaturas de una pestaña ya abierta pueden estar en memoria/caché; usa recarga completa. No continúes subiendo nuevas fotos durante el ensayo de recuperación. Comprueba que la cuenta sigue funcionando y que el backup y la copia de recuperación no se tocaron.

## Restauración posterior: SQLite y fotos del mismo conjunto

La autorización para el incidente no debe extenderse a una restauración sobre datos posteriores ajenos al ensayo. Anuncia qué punto recuperarás y comprueba que sigue siendo el demo exclusivo. Usa el backup identificado en Snapshooter; si hace falta descargarlo otra vez, recupéralo a una ubicación de staging nueva. Nunca restaures el manifiesto ni el registro del incidente sobre sí mismos.

1. Detén la app y cualquier escritor; conserva una copia forense de la SQLite, WAL/SHM si existen y fotos del estado post-incidente **fuera de storage**. No borres esos archivos para hacer espacio.
2. Verifica la copia de recuperación (`sqlite3 ... 'PRAGMA integrity_check;'` debe imprimir `ok`) y la correspondencia temporal con sus fotos. La recuperación puede requerir más tiempo que la demo si el backup disponible es grande o antiguo; no prometas cinco minutos.
3. Con todos los escritores detenidos, mueve el archivo SQLite activo **y sus sidecars si existen** a ese directorio forense y copia el `database.sqlite` coherente de recuperación a `/srv/cookie-jar/shared/storage/app/database.sqlite`. Mueve el directorio `private` actual a la ubicación forense y copia `recovery/<SET>/photos` a `/srv/cookie-jar/shared/storage/app/private`. No mezcles WAL antiguos con la base restaurada; no copies solo el `.sqlite` sobre una base aún abierta. No se ofrecen comandos masivos de borrado.
4. Devuelve propietario `www-data:www-data` por nombre, directorios 0700 y SQLite/fotos 0600, únicamente dentro del almacenamiento verificado de este demo. No alteres UID/GID ni permisos de otros servicios. Conserva `APP_KEY` y `.env` originales; no reinstales ni recrees la cuenta. Restaurar este mismo esquema no requiere `migrate:fresh`, y jamás debe ejecutarse. Si restauras un backup anterior a una versión de esquema, decide primero qué binario corresponde antes de migrar hacia adelante.
5. Ejecuta la comprobación contra el manifiesto **antes de nuevos logins/subidas**:

```sh
sudo -u www-data -g www-data python3 /srv/cookie-jar/current/scripts/demo_incident.py verify \
  --scope /etc/cookie-jar/incident.json \
  --manifest /srv/cookie-jar/incident-manifests/<INCIDENTE>.json
sudo systemctl start cookie-jar
sudo systemctl status cookie-jar --no-pager
```

`verify` exige que vuelvan los mismos IDs, filas, rutas y bytes (SHA256), frascos y fingerprint de cuenta. Falla si falta una foto o cambió un archivo. Si el backup es de un punto anterior al manifiesto, no declares una recuperación exacta ni cambies el manifiesto para hacerla pasar: explica la ventana de pérdida real.

Finalmente recarga el dashboard en `https://cookie-jar.jglz.io`: verifica el número de fotos, orden, lectura autenticada de imágenes y acceso denegado sin sesión; revisa logs. Conserva backup, manifiesto y registro del incidente para comparar. Devuelve `enabled` a `false` al terminar. Informa del backup utilizado y del estado final del servicio, sin exponer configuración secreta.

## Pruebas locales del script

```sh
python3 -m unittest discover -s tests -p 'test_*.py' -v
```

Estas pruebas crean bases y fotos desechables, prueban rechazo de scope/confirmación/backup incorrectos, traversal y symlinks, simulan el vaciado y verifican restauración e integridad de los archivos. No operan sobre la galería de desarrollo ni el despliegue y no llaman a Snapshooter. No hay automatización ejecutada por leer esta guía.
