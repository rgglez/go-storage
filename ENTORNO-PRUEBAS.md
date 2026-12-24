# Entorno de pruebas local de go-storage v5

**Diagnóstico del 18 de diciembre de 2026** sobre Debian GNU/Linux forky/sid, arquitectura x86-64. La revisión de referencia del proyecto es `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062`. Este informe complementa [la auditoría de la API](AUDITORIA-API.md) y permite preparar el entorno en sesiones posteriores.

Para probar con cuentas de AWS, Azure, Alibaba Cloud y Google, seguir la [sección 7.1](#71-preparación-de-las-cuentas-reales).

## 1. Conclusiones y prioridades

La máquina permite comenzar las primeras tres fases de la auditoría con las herramientas actuales. El núcleo, las pruebas locales y las firmas de OSS se pueden ejecutar sin cuentas cloud. La mayor ampliación de cobertura vendrá de añadir servidores locales para S3 y MinIO, Azure Blob, Google Cloud Storage y FTP.

| Prioridad | Software o entorno      | Servicios                  | Acción propuesta                                                                                                    |
| --------- | ----------------------- | -------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| Inmediata | OSS Emulator            | `oss`                    | Conservar la instalación existente y separar las pruebas compatibles de las que requieren un entorno más completo. |
| Alta      | MinIO Server y AWS CLI  | `s3`, `minio`, `obs` | Construir MinIO en Docker y preparar el bucket con AWS CLI en un contenedor efímero.                                |
| Alta      | Azurite y Azure CLI     | `azblob`                 | Crear el contenedor de blobs y validar el formato del endpoint.                                                      |
| Alta      | fake-gcs-server         | `gcs`                    | Crear un bucket local y adaptar la autenticación del cliente Go.                                                    |
| Alta      | vsftpd                  | `ftp`                    | Reproducir la modalidad de FTP pasivo que usa la integración continua.                                              |
| Media     | Kubo                    | `ipfs`                   | Proporcionar una API RPC y un gateway locales.                                                                       |
| Media     | Apache Hadoop           | `hdfs`                   | Ejecutar NameNode y DataNode de prueba con la JVM de la imagen.                                                      |
| Media     | rclone                  | `webdav`                 | Verificar WebDAV con el servidor de referencia de la [sección 6.7](#67-webdav-mediante-rclone).                      |
| Baja      | MicroCeph               | `cephfs`                 | Usar la máquina virtual `cephfs` de [QEMU/KVM](#68-cephfs-mediante-microceph-en-una-máquina-virtual).                |
| Baja      | TestPlanet y PostgreSQL | `storj`                  | Usar la [red local por TCP](#alternativa-local-con-testplanet-y-postgresql) verificada el 21 de diciembre.           |

**Alcance de la verificación.** Se inspeccionaron programas, servicios, imágenes locales, puertos, dependencias Go y workflows. Se ejecutaron las pruebas de las secciones 3 y 4. Para las instalaciones propuestas se consultaron fuentes oficiales y manifiestos de imágenes. La configuración de Compose se validó sintácticamente. Queda pendiente descargar las capas, construir MinIO, arrancar los contenedores y comprobar las integraciones. No se instaló software ni se cambió la configuración del sistema durante el diagnóstico.

## 2. Inventario de la computadora

| Recurso                        | Resultado observado                                                                                                                                                                   |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| CPU y memoria                  | 32 procesadores lógicos y 62 GiB de RAM.                                                                                                                                             |
| Espacio libre                  | 45 GiB en `/`, 428 GiB en `/home` y unos 633 GiB en el sistema de archivos de `/var/lib/docker`.                                                                                |
| Go                             | 1.27.5, en `/usr/local/go/bin/go`. En sesiones no interactivas puede faltar en `PATH`.                                                                                            |
| Compilación                   | GCC, Make y CGO habilitado.                                                                                                                                                           |
| Docker                         | Engine 29.10.2 operativo, Compose v5.8.1 y Buildx disponibles. El usuario de la máquina pertenece al grupo `docker`.                                                               |
| Java                           | OpenJDK 21 y 25. No se encontró Java 11, utilizado en el workflow de HDFS.                                                                                                           |
| Otros lenguajes                | Node.js 24.12.0, Python 3 y Ruby 3.3.14.                                                                                                                                              |
| Alibaba Cloud                  | OSS Emulator 1.0.0, `ossutil` 1.7.19, Thor 1.3.2, Builder 3.3.0 y WEBrick 1.9.2.                                                                                                    |
| Clientes y servidores ausentes | No se encontraron AWS CLI, Azure CLI, MinIO Server, Azurite, fake-gcs-server, Kubo, Hadoop HDFS, rclone ni un servidor FTP preparado para estas pruebas. Hay clientes FTP instalados. |
| Imágenes                      | No se identificaron imágenes locales preparadas para los servicios propuestos. El ejecutable `/usr/bin/mc` corresponde a Midnight Commander, no al cliente de MinIO.               |

Los recursos permiten levantar varios servicios simultáneamente. Conviene ejecutar los entornos más pesados, en especial Ceph y Storj, solo cuando se necesiten. El inventario es una fotografía de la máquina y puede cambiar entre sesiones.

### Comprobación al iniciar otra sesión

Ejecutar los bloques Bash desde la raíz del repositorio, en la misma terminal, salvo que se indique otro entorno. El acceso al socket de Docker y a los puertos de escucha puede estar restringido dentro de un agente aislado, aun cuando funcione en la sesión normal del usuario.

```bash
export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"
GO_STORAGE_ROOT="$(git rev-parse --show-toplevel)" || exit 1
export GO_STORAGE_ROOT
cd "$GO_STORAGE_ROOT" || exit 1
git status --short
go version
go env CGO_ENABLED
docker version
docker compose version
docker info --format '{{.DockerRootDir}}'
docker system df
df -h / /home /var/lib/docker
ss -lnt
```

## 3. Pruebas disponibles sin instalaciones adicionales

| Grupo comprobado con `go test -race`                    | Resultado      |
| --------------------------------------------------------- | -------------- |
| Módulo principal, `credential` y `endpoint`          | Satisfactorio. |
| `services/tar`                                          | Satisfactorio. |
| `services/memory` y su paquete de integración          | Satisfactorio. |
| `services/fs` y su integración habilitada expresamente | Satisfactorio. |
| `services/oss`, prueba de firma local de escritura      | Satisfactorio. |

Estos resultados se refieren a los casos existentes en la revisión auditada. Los casos adicionales de [AUDITORIA-API.md](AUDITORIA-API.md) muestran defectos que todavía carecen de pruebas de regresión permanentes.

```bash
(
  set -e
  for modulo in . credential endpoint services/tar services/memory services/fs; do
    (cd "$modulo" && STORAGE_FS_INTEGRATION_TEST=on \
      go test -mod=readonly -count=1 -race ./...)
  done
  (cd services/oss && go test -mod=readonly -count=1 -race -run '^TestQuerySign' -v .)
)
```

Cada servicio tiene su propio `go.mod`. Las pruebas de la raíz no recorren automáticamente los módulos anidados. En los ejemplos siguientes se invoca `go test` directamente para evitar que un `Makefile.env` local cambie los destinos. Revisar siempre los mensajes `SKIP` y el número de pruebas ejecutadas.

## 4. OSS Emulator instalado

### 4.1. Estado y resultados

El emulador está en `/usr/local/ossemulator/`. Existen el lanzador `run.sh`, los datos en `/var/lib/oss-emulator/`, los registros en `/var/log/oss/` y la unidad `/etc/systemd/system/ossemulator.service`. La unidad estaba inactiva y deshabilitada. No especifica el directorio de trabajo ni los parámetros de almacenamiento y puerto utilizados por el lanzador. No hace falta habilitarla para ejecutar una prueba aislada.

Durante la comprobación se abrió un puerto efímero en `127.0.0.1`, se creó un bucket temporal con HTTP 200 y se ejecutó [la suite OSS](services/oss/tests/storage_test.go) con credenciales ficticias. La instancia se detuvo al terminar.

| Prueba                                                                            | Resultado observado                                                                              |
| --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| Creación del bucket, eliminación, listado, metadatos del almacenamiento y rutas | Pasaron.                                                                                         |
| Lectura normal, con desplazamiento, tamaño, ambos parámetros y callback         | Pasaron.                                                                                         |
| Escritura normal, con tamaño, callback y casos de lector vacío                  | Pasaron.                                                                                         |
| `Stat`                                                                          | Falló con HTTP 400. El grupo `TestStorage` quedó fallido.                                    |
| `Append`                                                                        | Falló la comprobación inicial de existencia.                                                   |
| `CreateDir` y verificación posterior                                           | Falló al consultar metadatos.                                                                   |
| Multipart completo                                                                | Falló en operaciones de consulta, listado o cancelación.                                       |
| Enlaces                                                                           | Fallaron las operaciones de enlaces simbólicos.                                                 |
| Firma HTTP de escritura                                                           | Pasó por separado en [la prueba unitaria](services/oss/sign_test.go), sin depender del emulador. |

El SDK Go de OSS llama a `HEAD /bucket/objeto?objectMeta` desde `GetObjectMeta` y utiliza la misma operación en `IsObjectExist`. El emulador instalado clasifica la petición como `GET_OBJECT_META`. En `lib/emulator/server.rb`, el manejador `do_HEAD` solo acepta `HEAD_OBJECT`. El caso `GET_OBJECT_META` está en `do_GET`. La respuesta HTTP 400 se pudo correlacionar con el registro de la petición. Esto afecta a [Stat y CreateAppend](services/oss/storage.go).

Además, el [proyecto de Alibaba Cloud](https://github.com/aliyun/oss-emulator) documenta que no implementa `PutSymlink`, `GetSymlink`, `AbortMultipartUpload`, `ListMultipartUpload`, `ListParts` ni `UploadPartCopy`. Las pruebas de multipart y enlaces necesitan simulaciones adicionales o un bucket de pruebas real para cubrir el ciclo completo.

### 4.2. Repetir la prueba con datos aislados

Se puede utilizar la instalación Ruby directamente. El bloque redirige el registro y los objetos a un directorio temporal sin tocar los datos de la instalación. Comprueba que el puerto esté libre y que el proceso siga vivo antes de crear el bucket. El ejemplo reserva el puerto 8080 para OSS. La selección predeterminada ejecuta el subconjunto compatible.

```bash
(
  set -eu
  cd "$GO_STORAGE_ROOT/services/oss"
  puerto=8080
  if ss -H -lnt "sport = :$puerto" | grep -q .; then
    echo "El puerto $puerto está ocupado"
    exit 1
  fi
  temporal=$(mktemp -d)
  mkdir "$temporal/store"
  printf 'Datos y registro temporales en %s\n' "$temporal"
  ruby -I/usr/local/ossemulator/lib -remulator/cmdline \
    -e 'OssEmulator::Log.init(ARGV.shift); OssEmulator::CommandLine.start(ARGV)' \
    "$temporal/server.log" server -a 127.0.0.1 -p "$puerto" -r "$temporal/store" &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true' EXIT
  sleep 1
  kill -0 "$pid"
  curl --noproxy '*' -fsS --max-time 5 -X PUT "http://127.0.0.1:$puerto/gostorage-test"
  export STORAGE_OSS_ENDPOINT="http:127.0.0.1:$puerto"
  export STORAGE_OSS_CREDENTIAL=hmac:AccessKeyId:AccessKeySecret
  export STORAGE_OSS_NAME=gostorage-test STORAGE_OSS_INTEGRATION_TEST=on
  go test -mod=readonly -count=1 -v ./tests \
    -run '^TestStorage$/^Test(Delete|List|Metadata|Path|Read|String|Write)$'
)
```

Para repetir el diagnóstico completo, sustituir las dos últimas líneas de `go test` por `go test -mod=readonly -count=1 -v ./tests` dentro del mismo bloque. Se esperan los fallos indicados en la tabla. Si se decide adaptar el emulador, hacerlo en una copia versionada y probar primero la compatibilidad de `HEAD ?objectMeta`. Conservar la ejecución con el emulador original como referencia.

## 5. Preparación de los servicios Docker

### 5.1. Puertos y aislamiento

| Servicio        | Puerto TCP del host | Uso                                                   |
| --------------- | ------------------: | ----------------------------------------------------- |
| vsftpd          | 2121 y 21000–21009 | Control y conexiones pasivas.                         |
| fake-gcs-server |                4443 | API de GCS en HTTP local.                             |
| Kubo            |         5001 y 8081 | API RPC y gateway.                                    |
| HDFS            |   8020, 9866 y 9870 | RPC, datos e interfaz del NameNode.                   |
| OSS Emulator    |                8080 | Servidor Ruby de la sección 4.                       |
| WebDAV          |                8082 | Servidor de rclone.                                   |
| MinIO           |         9000 y 9002 | API S3 y consola. Se observó el puerto 9001 ocupado. |
| Azurite         |               10000 | API de blobs.                                         |

Los puertos del archivo de Compose se publican en la interfaz de bucle local. Los valores de autenticación son exclusivos de este laboratorio y se incluyen para poder repetir las pruebas. Los ejemplos crean y eliminan objetos. Verificar el endpoint antes de ejecutar una suite y evitar utilizar cuentas, directorios o buckets de producción.

### 5.2. Archivo de Compose

La definición está en [.github/lab/compose.yaml](.github/lab/compose.yaml). El siguiente comando la copia en un directorio temporal vacío y define la función `almacen_lab` para la terminal actual. La función fija el proyecto y el archivo de Compose, de modo que los comandos se pueden ejecutar desde cualquier subdirectorio. Al abrir una terminal nueva se puede recuperar la ruta impresa y volver a definir la función. Usar un nombre de proyecto distinto si ya hay otro laboratorio en ejecución.

```bash
LAB_STORAGE="$(mktemp -d)" || exit 1
export LAB_STORAGE
printf 'Directorio de Compose: %s\n' "$LAB_STORAGE"
cp "$GO_STORAGE_ROOT/.github/lab/compose.yaml" "$LAB_STORAGE/compose.yaml"
almacen_lab() {
  docker compose -p gostorage-lab -f "$LAB_STORAGE/compose.yaml" "$@"
}
almacen_lab --profile herramientas config --quiet
almacen_lab --profile herramientas config --services
```

El servicio MinIO se construye desde el código oficial mediante [dockerfile_inline](https://docs.docker.com/reference/compose-file/build/). El directorio vacío evita enviar el repositorio o archivos de configuración personales al proceso de construcción.

Para preparar un solo servidor, crear su bucket y obtener las variables de las pruebas existe además [up.sh](.github/lab/up.sh), que es lo que usa la integración continua. Trabaja en el proyecto `gostorage-test` y falla si los puertos ya están ocupados por otro laboratorio. En ese caso se puede usar otra dirección local con `LAB_HOST=127.0.0.2`, salvo con Azurite.

```bash
set -a; source <(.github/lab/up.sh services/s3); set +a
make test-report MODULES=services/s3
docker compose -p gostorage-test -f .github/lab/compose.yaml down
```

Los datos del laboratorio son desechables. En particular, Hadoop crea un directorio nuevo y formatea **únicamente el NameNode temporal dentro del contenedor** en cada arranque. Se desactivan los permisos HDFS para permitir que las pruebas creen directorios de primer nivel. Esta configuración está destinada a una máquina de desarrollo aislada.

Los manifiestos de AWS CLI, Azure CLI, Azurite, fake-gcs-server, vsftpd, Kubo, Hadoop y rclone se pudieron consultar para Linux amd64. Se fijó el identificador de contenido de vsftpd porque la etiqueta consultada era `latest`. Las consultas a las imágenes de MinIO en Quay y Docker Hub devolvieron errores de autorización. Se eligió la [versión de código publicada por MinIO en octubre de 2025](https://github.com/minio/minio/releases/tag/RELEASE.2025-10-15T17-29-55Z). Las imágenes base de compilación y las dependencias de Go se resolverán durante la construcción.

## 6. Instalación y pruebas por servicio

Los bloques presuponen que se ejecutaron las secciones 2 y 5.2. Se puede levantar un servicio a la vez. Si un proceso todavía está arrancando, comprobar `almacen_lab ps -a` y `almacen_lab logs --tail 80 SERVICIO` y repetir la comprobación de disponibilidad antes de ejecutar Go. Los comandos `pull` descargan imágenes, `build` construye la imagen local y `up -d` inicia los contenedores.

### 6.1. MinIO Server y AWS CLI para S3 y MinIO

Los workflows de [S3](.github/workflows/services-test-s3.yml) y [MinIO](.github/workflows/services-test-minio.yml) utilizan un servidor MinIO y AWS CLI para crear un bucket. La configuración de este informe utiliza la [imagen oficial de AWS CLI](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-docker.html) y un servidor construido desde una versión específica de MinIO. El [repositorio comunitario](https://github.com/minio/minio) está archivado desde el 25 de abril de 2026. Mantener este servidor como referencia de compatibilidad local.

**Instalación y preparación del bucket.** La primera construcción requiere acceso a las dependencias de Go. El cliente AWS se ejecuta en la red de Compose y accede al nombre interno `minio`. Los procesos Go de la máquina utilizan `127.0.0.1`.

```bash
almacen_lab build minio
almacen_lab up -d minio
almacen_lab --profile herramientas pull aws
almacen_lab run --rm aws --version
curl -fsS --retry 15 --retry-connrefused --retry-delay 2 \
  http://127.0.0.1:9000/minio/health/ready
almacen_lab run --rm aws --endpoint-url http://minio:9000 s3 mb s3://gostorage-test
almacen_lab run --rm aws --endpoint-url http://minio:9000 \
  s3api head-bucket --bucket gostorage-test
```

Si el bucket ya existe, omitir `s3 mb` y comprobarlo con `head-bucket`. La consola web está en `http://127.0.0.1:9002`. El contenedor de AWS CLI recibe únicamente las credenciales locales definidas en Compose.

**Integración con S3 y MinIO.** Ejecutar desde la raíz. S3 activa el direccionamiento por ruta en [setupTest](services/s3/tests/utils_test.go). Se usa la región local `us-east-1` para mantener la configuración alineada con el cliente AWS del laboratorio.

```bash
(
  cd "$GO_STORAGE_ROOT/services/s3" || exit 1
  export STORAGE_S3_INTEGRATION_TEST=on STORAGE_S3_NAME=gostorage-test
  export STORAGE_S3_ENDPOINT=http:127.0.0.1:9000 STORAGE_S3_LOCATION=us-east-1
  export STORAGE_S3_CREDENTIAL=hmac:gostoragelab:local-minio-pruebas
  export AWS_EC2_METADATA_DISABLED=true AWS_REGION=us-east-1
  go test -count=1 -race -v ./tests
)
(
  cd "$GO_STORAGE_ROOT/services/minio" || exit 1
  export STORAGE_MINIO_INTEGRATION_TEST=on STORAGE_MINIO_NAME=gostorage-test
  export STORAGE_MINIO_ENDPOINT=http:127.0.0.1:9000
  export STORAGE_MINIO_CREDENTIAL=hmac:gostoragelab:local-minio-pruebas
  go test -count=1 -race -v ./tests
)
```

**Pruebas de compatibilidad de OBS.** El SDK de Huawei instalado permite ejecutar las suites de almacenamiento y multipart contra el mismo bucket local. Este bloque utiliza exclusivamente credenciales del laboratorio. La [bitácora de F4.2](#2026-12-18--f42--obs) describe el alcance de la prueba.

```bash
(
  cd "$GO_STORAGE_ROOT/services/obs" || exit 1
  export STORAGE_OBS_INTEGRATION_TEST=on STORAGE_OBS_NAME=gostorage-test
  export STORAGE_OBS_ENDPOINT=http:127.0.0.1:9000
  export STORAGE_OBS_CREDENTIAL=hmac:gostoragelab:local-minio-pruebas
  GOPROXY=off go test -mod=readonly -race -count=1 -timeout=150s -json ./...
)
```

**Alternativa opcional.** Para contrastar el comportamiento de la API S3 con un segundo servidor se puede usar [SeaweedFS](https://github.com/seaweedfs/seaweedfs). La comprobación de su manifiesto permitió fijar el siguiente digest. El modo `mini` ofrece un entorno de desarrollo y puede crear un bucket inicial. Se publica en el puerto 8333 para que pueda coexistir con MinIO.

```bash
docker run -d --rm --name gostorage-seaweed \
  -p 127.0.0.1:8333:8333 \
  -e AWS_ACCESS_KEY_ID=gostoragelab -e AWS_SECRET_ACCESS_KEY=local-minio-pruebas \
  -e S3_BUCKET=gostorage-test \
  chrislusf/seaweedfs@sha256:f26673b1a6c7545d8b68f70513ebe07b71d2c5d1173357039e5b679bcb5ea168 \
  mini -dir=/data
docker logs --tail 30 gostorage-seaweed
```

Repetir el bloque de S3 con `STORAGE_S3_ENDPOINT=http:127.0.0.1:8333` y verificar que existe el bucket. Para apagarlo, ejecutar `docker stop gostorage-seaweed`. Para detener MinIO, usar `almacen_lab stop minio`. LocalStack queda fuera de la instalación inicial porque el proyecto ya dispone de pruebas sobre un servidor compatible con S3.

### 6.2. Azurite para Azure Blob Storage

[Azurite](https://learn.microsoft.com/en-us/azure/storage/common/storage-use-azurite) admite blobs, colas y tablas. **Azure Files queda fuera de su cobertura.** En `azblob` se comprobaron el almacenamiento, los directorios, el anexado, la [copia y las cargas multipart](#2026-12-18--f43--azure-blob) y los [ciclos de bloques y páginas](#2026-12-22--f61--bloques-y-páginas-de-azure-blob).

**Instalación y creación del contenedor.** El bloque emplea la [cuenta pública para desarrollo de Azurite](https://learn.microsoft.com/en-us/azure/storage/common/storage-connect-azurite) y [Azure CLI en Docker](https://learn.microsoft.com/en-us/cli/azure/run-azure-cli-docker). La CLI comparte el espacio de red de Azurite para que su dirección local llegue al emulador.

```bash
almacen_lab pull azurite
almacen_lab --profile herramientas pull azcli
almacen_lab up -d azurite
almacen_lab logs --tail 15 azurite
export AZURITE_LAB_KEY='Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=='
conexion="DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=$AZURITE_LAB_KEY;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"
almacen_lab run --rm azcli storage container create \
  --name gostorage-test --connection-string "$conexion"
almacen_lab run --rm azcli storage container exists \
  --name gostorage-test --connection-string "$conexion" --query exists -o tsv
```

**Adaptación del endpoint.** El [parser](endpoint/endpoint.go) admite host y puerto, pero no interpreta la ruta de cuenta que aparece después de `:10000`. Usar el formato de nombre de host documentado por Microsoft. Comprobar con `getent ahostsv4 devstoreaccount1.blob.localhost` que el nombre apunta a `127.0.0.1`. Si la resolución local falla, se puede añadir una entrada específica en `/etc/hosts` con permisos administrativos.

```text
127.0.0.1 devstoreaccount1.blob.localhost
```

Una vez comprobado el nombre, ejecutar la suite. El cliente usa [credenciales HMAC y una URL de servicio](services/azblob/utils.go#L123). Si falla la firma, comprobar primero el nombre de la cuenta y el host recibido por Azurite.

```bash
(
  cd "$GO_STORAGE_ROOT/services/azblob" || exit 1
  export STORAGE_AZBLOB_INTEGRATION_TEST=on STORAGE_AZBLOB_NAME=gostorage-test
  export STORAGE_AZBLOB_ENDPOINT=http:devstoreaccount1.blob.localhost:10000
  export STORAGE_AZBLOB_CREDENTIAL="hmac:devstoreaccount1:${AZURITE_LAB_KEY:?Falta la clave de Azurite}"
  go test -count=1 -race -v ./tests
)
```

Para detenerlo, ejecutar `almacen_lab stop azurite`. Si se añadió un alias temporal en `/etc/hosts`, retirarlo al desmantelar el laboratorio.

### 6.3. fake-gcs-server para Google Cloud Storage

El proyecto [fake-gcs-server](https://github.com/fsouza/fake-gcs-server) ofrece una imagen Docker y una biblioteca para pruebas Go. Se utiliza HTTP local en el puerto 4443 para evitar que el certificado de desarrollo interfiera con el cliente. El siguiente bloque crea un bucket de prueba. En ejecuciones posteriores, si ya existe, basta con consultarlo.

```bash
almacen_lab pull gcs
almacen_lab up -d gcs
curl -fsS --retry 12 --retry-connrefused --retry-delay 1 \
  http://127.0.0.1:4443/storage/v1/b
curl -fsS -X POST -H 'Content-Type: application/json' \
  -d '{"name":"gostorage-test"}' \
  'http://127.0.0.1:4443/storage/v1/b?project=gostorage-lab'
curl -fsS http://127.0.0.1:4443/storage/v1/b/gostorage-test
```

**Configuración comprobada.** La imagen 1.52.3 necesita `-public-host 127.0.0.1:4443` para servir las lecturas del SDK y `-backend memory` para conservar los nombres terminados en `/` que representan directorios virtuales. Con el almacenamiento en memoria se pierde el contenido al parar el proceso. Si se conserva una copia anterior de Compose, actualizar la línea `command` del servicio `gcs` según la sección 5.2 antes de preparar una nueva instancia. Al cambiar de puerto, ajustar también `-external-url`, `-public-host` y `STORAGE_EMULATOR_HOST`.

El [cliente](services/gcs/utils.go) deja que el SDK gestione el emulador cuando se define `STORAGE_EMULATOR_HOST` con una dirección de bucle local. El modo local rechaza credenciales explícitas y el transporte gRPC. Para usar el servicio real, quitar esa variable y proporcionar las credenciales habituales.

```bash
(
  cd "$GO_STORAGE_ROOT/services/gcs" || exit 1
  unset STORAGE_GCS_CREDENTIAL GOOGLE_APPLICATION_CREDENTIALS STORAGE_USE_GRPC
  export STORAGE_EMULATOR_HOST=http://127.0.0.1:4443
  export STORAGE_GCS_INTEGRATION_TEST=on STORAGE_GCS_NAME=gostorage-test
  export STORAGE_GCS_PROJECT_ID=gostorage-lab
  go test -count=1 -race -v ./tests
)
```

Para detenerlo, ejecutar `almacen_lab stop gcs`.

### 6.4. FTP mediante vsftpd

El [workflow de FTP](.github/workflows/services-test-ftp.yml) usa [fauria/vsftpd](https://github.com/fauria/docker-vsftpd) y también contempla [fclairamb/ftpserver](https://github.com/fclairamb/ftpserver). El repositorio incluye [la configuración de este último](services/ftp/tests/fclairamb-ftpserver/ftpserver.json), pero no se encontró el ejecutable en la máquina. Basta con instalar uno de los dos para empezar. Se eligió vsftpd para reproducir el trabajo de CI que usa Docker.

```bash
almacen_lab pull ftp
almacen_lab up -d ftp
curl -fsS --retry 12 --retry-connrefused --retry-delay 1 \
  --ftp-pasv --user user:password ftp://127.0.0.1:2121/
(
  cd "$GO_STORAGE_ROOT/services/ftp" || exit 1
  export STORAGE_FTP_INTEGRATION_TEST=on STORAGE_FTP_CREDENTIAL=basic:user:password
  export STORAGE_FTP_ENDPOINT=tcp:127.0.0.1:2121
  go test -count=1 -race -v ./tests
)
```

Un listado vacío puede ser correcto en una cuenta nueva. Se redujo el rango pasivo de CI a diez puertos para el laboratorio. Si el inicio de sesión funciona pero falla el listado, revisar el mapeo de esos puertos y `PASV_ADDRESS`. La suite comprueba también los directorios y la reanudación de listados. Para detener el servicio, ejecutar `almacen_lab stop ftp`.

### 6.5. Kubo para IPFS

El antiguo workflow de IPFS, retirado en F1.3, utilizaba las series antiguas 0.8 y 0.9. La propuesta usa [Kubo en Docker](https://docs.ipfs.tech/install/run-ipfs-inside-docker/) en modo sin conexión a la red pública, con la API y el gateway disponibles localmente. La compatibilidad del cliente Go con esta versión se debe comprobar.

```bash
almacen_lab pull ipfs
almacen_lab up -d ipfs
curl -fsS --retry 15 --retry-connrefused --retry-delay 2 \
  -X POST http://127.0.0.1:5001/api/v0/version
cid=$(printf 'prueba local' | almacen_lab exec -T ipfs ipfs add -Q)
curl -fsS "http://127.0.0.1:8081/ipfs/$cid"
(
  cd "$GO_STORAGE_ROOT/services/ipfs" || exit 1
  export STORAGE_IPFS_INTEGRATION_TEST=on
  export STORAGE_IPFS_ENDPOINT=http:127.0.0.1:5001
  export STORAGE_IPFS_GATEWAY=http:127.0.0.1:8081
  go test -count=1 -race -v ./tests
)
```

El gateway debería devolver `prueba local`. El puerto 8081 evita colisionar con OSS. Para detener el nodo, ejecutar `almacen_lab stop ipfs`.

### 6.6. Hadoop HDFS en un solo nodo

El antiguo workflow de HDFS, retirado en F1.3, utilizaba Java 11 y varias versiones de Hadoop entre 2.10.1 y 3.3.1. La [imagen de Apache Hadoop 3.4.1](https://hub.docker.com/r/apache/hadoop/tags) incluye su propia JVM. La receta adapta el [modo de un solo nodo](https://hadoop.apache.org/docs/stable/hadoop-project-dist/hadoop-common/SingleCluster.html) a un contenedor sin YARN. Para reproducir exactamente la matriz histórica de CI se necesitarían entornos adicionales con esas versiones.

```bash
almacen_lab pull hdfs
almacen_lab up -d hdfs
almacen_lab logs --tail 40 hdfs
almacen_lab exec -T hdfs hdfs dfsadmin -fs hdfs://hdfs:8020 -report
```

Esperar a que el informe muestre un DataNode activo y el NameNode salga del modo seguro. La consola web está en `http://127.0.0.1:9870`. Verificar una transferencia antes de ejecutar Go.

```bash
almacen_lab exec -T hdfs bash -ec '
  printf "prueba HDFS\n" | hdfs dfs -fs hdfs://hdfs:8020 -put -f - /comprobacion
  hdfs dfs -fs hdfs://hdfs:8020 -cat /comprobacion
'
(
  cd "$GO_STORAGE_ROOT/services/hdfs" || exit 1
  unset HADOOP_CONF_DIR HADOOP_HOME
  export STORAGE_HDFS_INTEGRATION_TEST=on STORAGE_HDFS_ENDPOINT=tcp:127.0.0.1:8020
  go test -count=1 -race -v ./tests
)
```

El cliente contacta primero con el NameNode y después con la dirección de datos que este anuncia. Si la prueba dentro del contenedor funciona pero Go falla al transferir bloques, revisar el acceso desde Linux a la dirección del DataNode en la red de Docker. Publicar el puerto RPC por sí solo no garantiza esa conectividad. Para detenerlo, ejecutar `almacen_lab stop hdfs`.

### 6.7. WebDAV mediante rclone

La imagen de [rclone](https://rclone.org/install/) permite levantar [un servidor WebDAV](https://rclone.org/commands/rclone_serve_webdav/) sobre un directorio local del contenedor. El [adaptador WebDAV](services/webdav/utils.go) se conecta en la primera operación. La [suite de integración](services/webdav/tests/storage_test.go) crea una colección exclusiva por prueba y la elimina al terminar. Usar un directorio de pruebas con permiso de escritura y borrado.

```bash
almacen_lab pull webdav
almacen_lab up -d webdav
curl -fsS --retry 12 --retry-connrefused --retry-delay 1 \
  -u lab:local-dav -X PROPFIND -H 'Depth: 0' http://127.0.0.1:8082/
(
  cd "$GO_STORAGE_ROOT/services/webdav" || exit 1
  export STORAGE_WEBDAV_ENDPOINT=http://127.0.0.1:8082
  export STORAGE_WEBDAV_CREDENTIAL=basic:lab:local-dav
  export STORAGE_WEBDAV_INTEGRATION_TEST=on
  go test -mod=readonly -race -count=1 -timeout=180s -v ./...
)
```

La consulta inicial debe devolver un documento XML de estado múltiple. Comprobar que se ejecutaron las cinco pruebas de integración y que no quedaron colecciones `go-storage-test-*` de esta ejecución. Véanse los [resultados de F5.3](#2026-12-20--f53--webdav). Para detenerlo, ejecutar `almacen_lab stop webdav`.

### 6.8. CephFS mediante MicroCeph en una máquina virtual

El laboratorio utiliza [QEMU con KVM en Debian](https://wiki.debian.org/KVM). KVM proporciona la aceleración por hardware, libvirt administra la máquina virtual y su red, y virt-manager permite usar la consola gráfica. El clúster de MicroCeph y sus discos de prueba se preparan dentro de Ubuntu Server. El [adaptador de CephFS](services/cephfs/) utiliza el montaje del kernel en Debian. El [constructor](services/cephfs/utils.go) comprueba que el directorio existe y pertenece a CephFS. El anfitrión se encarga de la autenticación.

**Si se reutiliza este equipo**, pasar directamente a la [comprobación del anfitrión](#comprobar-el-anfitrión-debian). El 21 de diciembre de 2026 se encontró la máquina `cephfs` en ejecución. No hace falta crear otra ni repetir la inicialización de un clúster existente.

#### Preparar un anfitrión Debian nuevo

Ejecutar en Debian con una cuenta que vaya a administrar las máquinas virtuales del sistema.

```bash
sudo apt update
sudo apt install qemu-system-x86 qemu-utils libvirt-daemon-system libvirt-clients virt-manager
sudo adduser "$USER" libvirt
```

Si la cuenta aún no pertenece al grupo `kvm`, añadirla con `sudo adduser "$USER" kvm`. Tras modificar los grupos, cerrar la sesión de escritorio y volver a entrar. La cuenta del laboratorio ya figura en ambos grupos. Una terminal o un agente iniciado antes del cambio puede conservar los permisos anteriores.

#### Comprobar el anfitrión Debian

```bash
id -nG
virt-host-validate qemu
virsh --readonly -c qemu:///system list --all
virsh --readonly -c qemu:///system net-list --all
```

Comprobar que las pruebas de virtualización por hardware y de acceso a `/dev/kvm` indiquen `PASS`. En este equipo con AMD-V se verificaron QEMU 11.1.4, libvirt 12.10.0 y virt-manager 5.1.0. Hubo dos avisos relacionados con el controlador de dispositivos de cgroups para usuarios sin privilegios y las extensiones de virtualización confidencial. La máquina `cephfs` estaba activa con KVM.

La red `default` utiliza NAT. Estaba activa y tenía deshabilitado el arranque automático. Si aparece inactiva tras reiniciar Debian, ejecutar `virsh -c qemu:///system net-start default` antes de arrancar la máquina. Para habilitar su inicio automático de forma opcional, usar `virsh -c qemu:///system net-autostart default`.

#### Crear o reutilizar la máquina de CephFS

Abrir `virt-manager --connect qemu:///system`. Si ya aparece `cephfs`, abrir su consola. Si está apagada, iniciarla desde la interfaz o con `virsh -c qemu:///system start cephfs`. Para crearla en otro equipo, seleccionar **Crear una nueva máquina virtual**, elegir la imagen ISO de Ubuntu Server y personalizar el hardware antes de iniciar la instalación.

| Recurso | Configuración observada en libvirt |
|---|---|
| Nombre y perfil del sistema | `cephfs`, Ubuntu 24.04 LTS |
| Procesador y memoria | 4 CPU virtuales y 8 GiB de RAM |
| Disco del sistema | `vda` de 40 GiB, formato QCOW2 y bus VirtIO |
| Red | Adaptador VirtIO en la red NAT `default` |

En una instalación nueva, reservar espacio dentro del sistema de archivos de Ubuntu para los tres archivos de 2 GiB que se usaron en este laboratorio, además del sistema y los registros. Para consultar la dirección que asignó el servidor DHCP de libvirt, ejecutar en Debian `virsh --readonly -c qemu:///system domifaddr cephfs --source lease`. La consola de virt-manager también permite trabajar sin SSH.

#### Preparar y verificar MicroCeph dentro de Ubuntu

Desde la consola de la máquina virtual, comprobar primero el espacio disponible con `df -h /var` y la instalación con `snap list microceph`. Si MicroCeph ya está instalado, consultar `sudo microceph status` y `sudo microceph.ceph fs ls` antes de crear recursos. Si el volumen `gostorage` ya existe, pasar a las comprobaciones finales.

En una máquina nueva con `snapd`, crear el [clúster de un nodo de MicroCeph](https://github.com/canonical/microceph) con dispositivos de bucle. Ejecutar este bloque una sola vez. Repetir `disk add` agregaría otros tres dispositivos.

```bash
sudo snap install microceph
sudo microceph cluster bootstrap
sudo microceph disk add loop,2G,3
sudo microceph status
sudo microceph.ceph status
```

Cuando los tres servicios de almacenamiento (OSD) estén activos y dentro del clúster, crear el [volumen de CephFS](https://docs.ceph.com/en/latest/cephfs/fs-volumes/) con `sudo microceph.ceph fs volume create gostorage`. Si el nodo carece de un servidor de metadatos (MDS), [habilitarlo](https://canonical.com/ceph/docs/v19.2.0squid/reference/commands/enable/) con `sudo microceph enable mds`.

```bash
sudo microceph.ceph status
sudo microceph.ceph fs ls
sudo microceph.ceph fs status gostorage
```

Verificar que aparezcan tres OSD en estado `up` e `in`, el volumen `gostorage` y un MDS activo. Mantener la máquina encendida mientras Debian tenga montado el volumen.

**Verificación del 21 de diciembre de 2026.** En la consola de Ubuntu, Ceph Squid 19.2.3 mostró el volumen `gostorage` con el MDS `cephfs` activo. Durante el arranque solo dos OSD estaban en estado `up` y apareció `HEALTH_WARN`. En la comprobación posterior, el usuario confirmó que el clúster estaba sano y los tres OSD estaban en estado `up`.

Desde Debian se confirmó la dirección de la máquina en la concesión DHCP de libvirt y se recibió el saludo del protocolo Ceph v2 en `192.168.122.147:3300`. La dirección puede cambiar.

#### Montar el volumen en Debian

El laboratorio usa [el cliente del kernel](https://docs.ceph.com/en/squid/cephfs/mount-using-kernel-driver/) y `ceph-common` 20.2.5. La [identidad CephX](https://docs.ceph.com/en/squid/cephfs/client-auth/) `client.gostorage` tiene acceso de lectura y escritura a la raíz del volumen de pruebas `gostorage`. Debian utiliza `/etc/ceph/ceph.conf` y `/etc/ceph/ceph.client.gostorage.keyring`. Mantener este último archivo con permisos `0600`, fuera del repositorio.

En una sesión nueva, comprobar el montaje con `findmnt -M /mnt/gostorage -o TARGET,FSTYPE,SOURCE`. Si ya aparece el volumen correcto con tipo `ceph`, pasar directamente a las pruebas. Para volver a montarlo con la configuración existente, ejecutar en Debian lo siguiente.

```bash
sudo mkdir -p /mnt/gostorage
sudo mount -t ceph gostorage@.gostorage=/ /mnt/gostorage
findmnt -M /mnt/gostorage -o TARGET,FSTYPE,SOURCE
```

Tras verificar el montaje, si falta el directorio de pruebas, crearlo una sola vez con `sudo install -d -m 700 -o "$USER" /mnt/gostorage/tests` desde la cuenta que ejecutará Go.

#### Probar el adaptador CephFS

Desde la raíz del repositorio, ejecutar las [pruebas de F5.5](#2026-12-21--f55--cephfs). Basta con indicar la ruta absoluta del directorio de trabajo. El proceso de Go utiliza los permisos del usuario sobre el montaje existente. Mantener el volumen montado durante toda la ejecución y cerrar las instancias antes de desmontarlo.

#### Comprobación adicional del montaje con el adaptador FS

Ejecutar desde la raíz del repositorio. El bloque comprueba el volumen y la ubicación del directorio antes de escribir. Se compila el binario en Debian y se dirige únicamente el almacenamiento temporal de las pruebas a CephFS.

```bash
(
  set -eu
  export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
  cd services/fs
  findmnt -rn -M /mnt/gostorage -t ceph -o SOURCE | grep -E '^gostorage@[^.]+\.gostorage=/$'
  test "$(realpath /mnt/gostorage/tests)" = /mnt/gostorage/tests
  test "$(findmnt -rn -T /mnt/gostorage/tests -o TARGET)" = /mnt/gostorage
  test -w /mnt/gostorage/tests
  tmp=$(mktemp -d /mnt/gostorage/tests/fs-check.XXXXXXXX)
  trap 'rmdir -- "$tmp"' EXIT
  STORAGE_FS_INTEGRATION_TEST=on go test -mod=readonly -race -count=1 -v \
    -timeout=3m -exec "env TMPDIR=$tmp" ./tests
)
```

El 21 de diciembre de 2026, sobre `de6d77d`, pasaron las 32 pruebas y subpruebas de [FS](services/fs/tests/storage_test.go) sin omisiones. Se comprobaron lecturas por rangos, escrituras, metadatos, listados, eliminación, directorios, anexado, copias, movimientos y enlaces. Se verificó que el directorio temporal desapareció al finalizar. Esta comprobación se ejecutó con el adaptador genérico de archivos. La siguiente entrada sobre [F5.5](#2026-12-21--f55--cephfs) recoge la integración del adaptador específico.

Antes de apagar la máquina virtual, cerrar los procesos que utilicen el volumen y ejecutar `sudo umount /mnt/gostorage` en Debian. Una vez desmontado, apagar Ubuntu desde su consola o solicitar el apagado con `virsh -c qemu:///system shutdown cephfs`.

### 6.9. Red local de Storj con Docker Compose

**Para ejecutar las pruebas del adaptador**, usar [TestPlanet y PostgreSQL](#alternativa-local-con-testplanet-y-postgresql). La [comprobación del 21 de diciembre](#2026-12-21--storj-con-testplanet-y-storj-up) confirmó que esta opción funciona por TCP. El procedimiento de Docker Compose sigue bloqueado por el registro de imágenes de Storj Up v1.2.11.

Antes de descargar imágenes o solicitar credenciales, comprobar el registro con `getent ahosts img.dev.storj.io`. Si ya existe el proyecto, ejecutar desde su directorio `docker compose -p gostorage-storj config --images` y comparar con `docker image ls`. Si el dominio no se resuelve y faltan las imágenes, pasar a TestPlanet. Una validación correcta de Compose solo confirma la configuración.

**Incidencia del 19 de diciembre de 2026.** Storj Up v1.2.11 generó referencias a `img.dev.storj.io/storjup/` para `storj:1.125.2`, `edge:1.97.0` y `spanner-emulator:1.5.31`. El DNS del laboratorio y Google Public DNS devolvieron `NXDOMAIN` para ese registro. Con esas imágenes ausentes, el satélite no arrancó y `credentials` siguió reintentando en el puerto 7777. El aviso sobre el campo obsoleto `version` es independiente. Antes de repetir la instalación, comprobar que se puede resolver el registro de las imágenes de la versión elegida.

[Storj Up](https://github.com/storj/up) genera un proyecto Compose con satélite, nodos y servicios auxiliares. El generador se instala con Go en un directorio temporal dedicado. Los servidores se ejecutan en Docker. Comprobar los puertos que publique la configuración generada, ya que este proyecto es independiente del anterior y puede tener otros valores predeterminados.

```bash
STORJ_LAB="$(mktemp -d)" || exit 1
export STORJ_LAB
mkdir "$STORJ_LAB/bin" "$STORJ_LAB/cluster"
GOBIN="$STORJ_LAB/bin" go install storj.io/storj-up@latest
go version -m "$STORJ_LAB/bin/storj-up"
(
  cd "$STORJ_LAB/cluster" || exit 1
  "$STORJ_LAB/bin/storj-up" init db,core,admin,edge,minimal
  docker compose -p gostorage-storj config --services
  docker compose -p gostorage-storj config --quiet
)
```

Registrar la versión resuelta del generador para repetir la instalación. Revisar el archivo de Compose en `$STORJ_LAB/cluster`, los puertos ocupados y las direcciones anunciadas por los nodos. Si la configuración expone puertos fuera de la máquina, limitar las publicaciones al entorno de pruebas o usar una máquina virtual privada. Arrancar la red cuando la configuración sea adecuada.

```bash
(
  cd "$STORJ_LAB/cluster" || exit 1
  docker compose -p gostorage-storj up -d || exit 1
  docker compose -p gostorage-storj ps || exit 1
  timeout 60s "$STORJ_LAB/bin/storj-up" credentials
)
```

El último comando muestra datos de acceso. Conservarlos fuera de Git y de las bitácoras. Si la red todavía está arrancando, revisar los registros y volver a solicitar las credenciales. Crear un bucket `gostorage-test` desde la consola del satélite local o mediante Uplink con el acceso de esa red. Confirmar que el permiso de acceso corresponde a la red de pruebas y al bucket elegido.

[El cliente Storj](services/storj/utils.go) llama a `uplink.ParseAccess`. Aunque el formato de la biblioteca usa el prefijo `apikey:`, su valor debe ser el **access grant serializado** de Storj. Las claves del gateway S3 no sirven para esta llamada.

```bash
(
  cd "$GO_STORAGE_ROOT/services/storj" || exit 1
  read -r -s -p 'Access grant de la red local: ' grant
  printf '\n'
  export STORAGE_STORJ_CREDENTIAL="apikey:${grant:?Falta el access grant}"
  export STORAGE_STORJ_NAME=gostorage-test STORAGE_STORJ_INTEGRATION_TEST=on
  go test -count=1 -race -v ./tests
)
```

Para detener esta red de manera independiente, ejecutar lo siguiente.

```bash
(cd "$STORJ_LAB/cluster" && docker compose -p gostorage-storj down)
```

#### Alternativa local con TestPlanet y PostgreSQL

El [ensayo de integración](services/storj/tests/testdata/planet_test.go) usa [TestPlanet](https://pkg.go.dev/storj.io/storj/private/testplanet) del servidor Storj v1.143.2. Se compila desde el módulo del servidor para mantener separadas sus dependencias de las de Uplink v1.13.0 en el adaptador. El ensayo prepara PostgreSQL en un directorio temporal con un socket Unix privado, usa un satélite y cuatro nodos en `127.0.0.1` y pasa un permiso temporal a las pruebas del adaptador. No necesita el registro de imágenes de Storj Up.

Se requieren Go, las herramientas de PostgreSQL y las dependencias del servidor en la caché de módulos de Go. En el laboratorio se encontró el código del servidor al instalar Storj Up. Si el módulo ya está disponible y faltan dependencias, solicitar al usuario que prepare la caché. En este laboratorio se usó el siguiente comando desde el módulo del servidor.

```bash
(
  cd "$(go env GOMODCACHE)/storj.io/storj@v1.143.2" || exit 1
  GOPROXY=https://proxy.golang.org,direct go build -mod=readonly ./private/testplanet
)
```

Una vez preparada la caché, ejecutar desde la raíz de go-storage con las descargas desactivadas. El ensayo crea el bucket y el permiso de acceso, compila las pruebas del adaptador con `-race` y detiene PostgreSQL al finalizar. Con Go 1.27.5, el servidor falló en `quic-go` v0.53.0 al procesar un ticket de sesión TLS. El ensayo desactiva QUIC mediante `testplanet.DisableQUIC` y usa TCP.

```bash
(
  umask 077
  export GO_STORAGE_STORJ_DIR="$PWD/services/storj"
  export PATH="/usr/local/go/bin:/usr/lib/postgresql/18/bin:$PATH" GOPROXY=off
  cd "$(go env GOMODCACHE)/storj.io/storj@v1.143.2" || exit 1
  go test -mod=readonly -count=1 -v -timeout=5m "$GO_STORAGE_STORJ_DIR/tests/testdata/planet_test.go"
)
```

Los resultados se registran en [F4.10](#2026-12-19--f410--azure-files-y-storj) y en la [comprobación del 21 de diciembre](#2026-12-21--storj-con-testplanet-y-storj-up).

## 7. Cobertura prevista y servicios externos

Los 27 servicios quedan repartidos en los siguientes grupos. La disponibilidad de un servidor de referencia es independiente de la madurez del cliente Go.

| Cobertura                            | Backends                                                                                                        | Condición                                                                                                                                                        |
| ------------------------------------ | --------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Local comprobada                     | `memory`, `fs`, `tar`, `zip`                                                                            | Pasaron las suites locales. [ZIP](#2026-12-20--f52--zip) incluye lecturas de archivos ZIP64 y comparaciones con Info-ZIP.                                          |
| Local parcial comprobada             | `oss`, `obs`, `us3`                                                                                       | OSS Emulator cubre operaciones básicas de OSS. MinIO permite probar el SDK de OBS y las operaciones de objetos de [US3](#2026-12-21--f54--us3).                   |
| Local probada con contenedores       | `s3`, `minio`, `azblob`, `gcs`, `ftp`, `ipfs`, `hdfs`, `webdav`                                 | Véanse las ejecuciones por módulo y los ajustes necesarios de GCS en la bitácora.                                                                              |
| Local con red de desarrollo          | `storj`                                                                                                       | TestPlanet por TCP con PostgreSQL temporal, un satélite y cuatro nodos. Verificado en F4.10.                                                                     |
| Local con máquina virtual           | `cephfs` | [MicroCeph en QEMU/KVM](#68-cephfs-mediante-microceph-en-una-máquina-virtual) con montaje del kernel de Linux. Se verificaron las [14 operaciones habilitadas](#2026-12-21--f55--cephfs). |
| Simulación HTTP y cuentas de prueba | `azfile`, `bos`, `cos`, `dropbox`, `gdrive`, `kodo`, `ocios`, `onedrive`, `qingstor`, `uss` | No se verificó una alternativa local que cubra de extremo a extremo las respectivas API. OCI tiene una [simulación HTTPS](#2026-12-19--f51--oci-object-storage). |

Para el último grupo, empezar con servidores de prueba de [net/http/httptest](https://pkg.go.dev/net/http/httptest), incluido en Go. Cuando el SDK lo permita, inyectar el endpoint o el transporte HTTP y reproducir respuestas válidas, errores y paginación. Una cuenta específica de pruebas sigue siendo importante para comprobar autenticación, permisos, firmas, límites y particularidades de cada proveedor. Un endpoint compatible con S3 solo ejercita el adaptador nativo del proveedor si ese adaptador utiliza realmente dicho protocolo.

### 7.1. Preparación de las cuentas reales

Pasos para probar Amazon S3, Azure Blob, Azure Files, Alibaba Cloud OSS, Google Cloud Storage y Google Drive contra el servicio alojado. **Fecha prevista:** martes 29 de diciembre de 2026.

| Servicio | Qué preparar | Observación |
| --- | --- | --- |
| [Amazon S3](#amazon-s3) | Bucket, usuario IAM y clave de acceso | Ninguna |
| [Azure Blob y Azure Files](#azure-blob-y-azure-files) | Una cuenta de almacenamiento con un contenedor y un recurso compartido | Sirve la misma cuenta para ambos |
| [Alibaba Cloud OSS](#alibaba-cloud-oss) | Bucket, usuario RAM y clave de acceso | Región fuera de China continental |
| [Google Cloud Storage](#google-cloud-storage) | Proyecto con facturación, bucket y cuenta de servicio | La organización puede impedir crear claves |
| [Google Drive](#google-drive) | Cliente OAuth y token de renovación | No sirve una cuenta de servicio. El token caduca a los 7 días |

#### Antes de empezar

1. Usar recursos vacíos y exclusivos para las pruebas. Las suites escriben y borran dentro de directorios con nombre UUID, pero la clave da acceso a más.
2. Configurar una alerta de gasto en cada cuenta. Los archivos son pequeños, de 8 MiB como máximo, aunque cada suite hace cientos de solicitudes.
3. Comprobar que el reloj está sincronizado con `timedatectl`. Las firmas fallan si está desviado.
4. Crear el archivo de credenciales fuera del repositorio:

   ```bash
   install -m 600 /dev/null ~/Desarrollo/go-storage_lab/cuentas.env
   ```

5. Copiar en él esta plantilla y completar los valores en los apartados siguientes. Las comillas simples son necesarias, porque las claves pueden contener `+`, `/` y `=`.

   ```bash
   # Amazon S3
   STORAGE_S3_CREDENTIAL='hmac:ACCESS_KEY_ID:SECRET_ACCESS_KEY'
   STORAGE_S3_NAME='BUCKET'
   STORAGE_S3_LOCATION='us-east-1'

   # Azure Blob
   STORAGE_AZBLOB_CREDENTIAL='hmac:CUENTA:CLAVE'
   STORAGE_AZBLOB_NAME='CONTENEDOR'
   STORAGE_AZBLOB_ENDPOINT='https:CUENTA.blob.core.windows.net'

   # Azure Files
   STORAGE_AZFILE_CREDENTIAL='hmac:CUENTA:CLAVE'
   STORAGE_AZFILE_NAME='RECURSO_COMPARTIDO'
   STORAGE_AZFILE_ENDPOINT='https:CUENTA.file.core.windows.net'

   # Alibaba Cloud OSS
   STORAGE_OSS_CREDENTIAL='hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET'
   STORAGE_OSS_NAME='BUCKET'
   STORAGE_OSS_ENDPOINT='https:oss-REGION.aliyuncs.com'

   # Google Cloud Storage
   STORAGE_GCS_CREDENTIAL='file:/RUTA/ABSOLUTA/gcs.json'
   STORAGE_GCS_NAME='BUCKET'
   STORAGE_GCS_PROJECT_ID='ID_DEL_PROYECTO'

   # Google Drive
   STORAGE_GDRIVE_CREDENTIAL='file:/RUTA/ABSOLUTA/gdrive.json'
   STORAGE_GDRIVE_NAME='pruebas'
   ```

El endpoint se escribe `https:servidor`, sin `//`. No hace falta instalar ninguna herramienta. Todo se puede preparar en las consolas web.

#### Amazon S3

1. En S3, crear un bucket de uso general en la región elegida. Conservar los valores predeterminados: acceso público bloqueado, ACL deshabilitadas, control de versiones desactivado y cifrado SSE-S3.
2. En IAM, crear una política con este contenido y el nombre del bucket:

   ```json
   {
     "Version": "2012-10-17",
     "Statement": [
       {
         "Effect": "Allow",
         "Action": ["s3:ListBucket", "s3:ListBucketMultipartUploads"],
         "Resource": "arn:aws:s3:::BUCKET"
       },
       {
         "Effect": "Allow",
         "Action": ["s3:GetObject", "s3:PutObject", "s3:DeleteObject", "s3:AbortMultipartUpload", "s3:ListMultipartUploadParts"],
         "Resource": "arn:aws:s3:::BUCKET/*"
       }
     ]
   }
   ```

3. Crear un usuario IAM sin acceso a la consola y asociarle solo esa política.
4. Crear una clave de acceso para el usuario. El secreto se muestra una sola vez. El adaptador no admite credenciales temporales con token de sesión, como las de IAM Identity Center.
5. Completar las tres variables `STORAGE_S3_*`. `STORAGE_S3_LOCATION` debe coincidir con la región del bucket. No definir `STORAGE_S3_ENDPOINT`, que es para MinIO.

#### Azure Blob y Azure Files

1. Crear una cuenta de almacenamiento estándar de uso general v2 con redundancia LRS.
2. En las opciones avanzadas, **dejar desactivado el espacio de nombres jerárquico**. Con él activo, Azure [no admite las operaciones de páginas](https://learn.microsoft.com/en-us/azure/storage/blobs/data-lake-storage-known-issues) y fallarían `TestPager`, `TestPageReplacement` y `TestPageMaxUpdate`. No se puede desactivar después.
3. Dejar activado el [acceso con clave de cuenta](https://learn.microsoft.com/en-us/azure/storage/common/shared-key-authorization-prevent). Los dos adaptadores solo aceptan ese método.
4. Permitir el acceso desde redes públicas, al menos desde la IP propia.
5. En la protección de datos, desactivar la eliminación temporal de blobs, contenedores y recursos compartidos, y también el control de versiones. Así no se factura el contenido ya borrado.
6. Crear un contenedor privado de blobs y un recurso compartido de archivos SMB.
7. Copiar el nombre de la cuenta y una de sus dos claves del apartado de claves de acceso. **Esa clave da control total sobre la cuenta de almacenamiento**, por eso conviene que sea exclusiva de las pruebas.
8. Completar las variables `STORAGE_AZBLOB_*` y `STORAGE_AZFILE_*`. La credencial es la misma y cambian el nombre y el endpoint.

`TestServicer` de Azure Files se activa por separado con `STORAGE_AZFILE_SERVICE_TEST=on`. Crea y elimina un recurso compartido nuevo.

#### Alibaba Cloud OSS

**Firma.** Alibaba Cloud [retiró la firma V1](https://www.alibabacloud.com/en/notice/notice_on_the_discontinuation_of_the_oss_v1_signature_algorithm_40f) para las cuentas nuevas desde el 1 de marzo de 2025 y para los [buckets nuevos](https://www.alibabacloud.com/help/en/oss/developer-reference/guidelines-for-upgrading-v1-signatures-to-v4-signatures) desde el 1 de septiembre de 2025. El adaptador firma con V4 cuando conoce la región, que deduce del endpoint regional. Conviene usar un bucket nuevo, porque confirma que se acepta V4.

Pasos en la cuenta:

1. Crear un bucket privado de clase estándar, sin control de versiones. Elegir una región **fuera de China continental**, por ejemplo `us-west-1`. Las cuentas que activaron OSS desde el 20 de marzo de 2025 [no pueden usar el endpoint público](https://www.alibabacloud.com/help/en/oss/user-guide/0048-00000401) para los datos de los buckets de China continental.
2. En RAM, crear una política personalizada:

   ```json
   {
     "Version": "1",
     "Statement": [
       {
         "Effect": "Allow",
         "Action": "oss:*",
         "Resource": ["acs:oss:*:*:BUCKET", "acs:oss:*:*:BUCKET/*"]
       }
     ]
   }
   ```

3. Crear un usuario RAM con acceso por API, asociarle esa política y generar una clave de acceso.
4. Completar las variables `STORAGE_OSS_*`. El endpoint es el de la región, sin el nombre del bucket, por ejemplo `https:oss-us-west-1.aliyuncs.com`.

#### Google Cloud Storage

1. Crear un proyecto exclusivo, vincularle una cuenta de facturación y habilitar la API de Cloud Storage. Anotar el **ID** del proyecto, que puede diferir del nombre.
2. Crear un bucket regional de clase Standard, con acceso uniforme y prevención del acceso público. No activar el control de versiones ni una política de retención.
3. Desactivar la eliminación temporal, [activa de forma predeterminada](https://docs.cloud.google.com/storage/docs/disable-soft-delete). Si se conserva, se facturan los objetos borrados y las partes temporales de las cargas multipart.
4. En IAM, crear una cuenta de servicio sin funciones en el proyecto.
5. En los permisos del bucket, concederle la función **Administrador de objetos de Storage** (`roles/storage.objectAdmin`).
6. Crear una clave JSON para esa cuenta, guardarla con permisos `600` fuera del repositorio y completar las variables `STORAGE_GCS_*`.

Si el paso 6 se rechaza por `iam.disableServiceAccountKeyCreation`, el proyecto pertenece a una organización con las [restricciones predeterminadas](https://docs.cloud.google.com/organization-policy/manage-baseline-constraints) de Google. Se puede crear el proyecto sin organización o pedir una excepción a su administrador.

#### Google Drive

**No usar una cuenta de servicio.** Carece de cuota de almacenamiento, y Drive rechaza las escrituras con `storageQuotaExceeded`. El adaptador tampoco trabaja con unidades compartidas. Se necesita OAuth con una cuenta de usuario.

El permiso solicitado (`https://www.googleapis.com/auth/drive`) da acceso a **todo** el Drive de esa cuenta, y el adaptador borra de forma definitiva, sin pasar por la papelera. Es preferible una cuenta de Google secundaria. Las pruebas crean carpetas con nombre UUID en la raíz de Mi unidad y las eliminan al terminar. No se puede limitar la suite a una carpeta concreta.

1. En un proyecto de Google Cloud, que puede ser el de GCS, habilitar la API de Google Drive.
2. Configurar la pantalla de consentimiento de OAuth como **externa**, en estado de prueba, y añadir la cuenta de Drive como usuario de prueba.
3. Crear un ID de cliente OAuth de tipo **aplicación web** con este URI de redirección autorizado: `https://developers.google.com/oauthplayground`.
4. Abrir [OAuth Playground](https://developers.google.com/oauthplayground/). En la configuración (icono de engranaje), marcar **Use your own OAuth credentials** e introducir el ID y el secreto del cliente. Sin ese paso, el token se revoca a las 24 horas.
5. Escribir el permiso `https://www.googleapis.com/auth/drive`, autorizarlo con la cuenta de prueba y aceptar el aviso de aplicación no verificada.
6. Pulsar **Exchange authorization code for tokens** y copiar el `refresh_token`.
7. Crear `gdrive.json` con permisos `600` fuera del repositorio:

   ```json
   {
     "type": "authorized_user",
     "client_id": "ID_DEL_CLIENTE",
     "client_secret": "SECRETO_DEL_CLIENTE",
     "refresh_token": "TOKEN_DE_RENOVACION"
   }
   ```

8. Completar `STORAGE_GDRIVE_CREDENTIAL`. `STORAGE_GDRIVE_NAME` es solo una etiqueta.

**Hacer los pasos 4 a 7 el lunes 28 o el mismo martes.** En estado de prueba, el token caduca a los 7 días.

#### Ejecución

Desde la raíz del repositorio, en una terminal nueva. El bloque retira las variables del laboratorio, que desviarían las pruebas a los servidores locales.

```bash
probar_cuenta() (
  servicio=${1:?Indicar un servicio}; shift
  unset STORAGE_EMULATOR_HOST STORAGE_USE_GRPC STORAGE_S3_ENDPOINT AWS_ENDPOINT_URL AWS_ENDPOINT_URL_S3
  set -a
  . ~/Desarrollo/go-storage_lab/cuentas.env || exit 1
  set +a
  export "STORAGE_${servicio^^}_INTEGRATION_TEST=on"
  cd "services/$servicio" && go test -race -count=1 -timeout 30m -v "$@" ./tests
)
```

1. Empezar por una suite, para comprobar las credenciales y los permisos: `probar_cuenta s3 -run '^TestStorage$'`.
2. Si pasa, ejecutar el módulo completo: `probar_cuenta s3`.
3. Repetir con `azblob`, `azfile`, `oss`, `gcs` y `gdrive`, de uno en uno.
4. Hacer las comprobaciones adicionales de [CONTRIBUTING.md](docs/README/CONTRIBUTING.md#checks-that-need-provider-access). En Azure Files, `TestWriteRanges` ya comprueba los archivos de más de 4 MiB.

| Error | Causa probable |
| --- | --- |
| `SignatureDoesNotMatch`, `RequestTimeTooSkewed` o `AuthenticationFailed` | Clave mal copiada o reloj desviado |
| `PermanentRedirect` o `AuthorizationHeaderMalformed` en S3 | La región no coincide con la del bucket |
| `KeyBasedAuthenticationNotPermitted` en Azure | Acceso con clave de cuenta desactivado |
| `V1 signature is forbidden` en OSS | Endpoint sin región. Usar el regional o definir `STORAGE_OSS_LOCATION` |
| `PublicEndpointForbidden` en OSS | Bucket en China continental |
| `invalid_grant` en Google Drive | Token caducado o revocado |
| `accessNotConfigured` en Google Drive | API sin habilitar en el proyecto del cliente OAuth |

Antes de compartir un registro, revisar que no contenga claves ni URL firmadas.

#### Limpieza

1. Vaciar y eliminar los buckets, el contenedor y el recurso compartido. En S3 y OSS, revisar también las cargas multipart pendientes. En Azure Files quedan directorios UUID vacíos, porque la suite no los elimina.
2. En Google Drive, eliminar las carpetas UUID que hayan quedado tras una ejecución interrumpida.
3. Revocar las claves de IAM y RAM, regenerar la clave de Azure o eliminar la cuenta de almacenamiento, y borrar la clave de la cuenta de servicio.
4. Retirar el acceso de la aplicación en los [permisos de la cuenta de Google](https://myaccount.google.com/permissions) y eliminar el cliente OAuth.
5. Eliminar `cuentas.env`, `gcs.json` y `gdrive.json`.

**Estado.** Estos pasos se redactaron a partir del código de los adaptadores y de la documentación de los proveedores. Todavía no se han ejecutado contra las cuentas. S3 y Google Drive aceptaron el formato de las credenciales al crear el cliente sin conexión.

## 8. Operación y continuidad entre sesiones

### 8.1. Verificación y apagado

```bash
almacen_lab ps -a
almacen_lab logs --tail 50
almacen_lab stop
```

`almacen_lab stop` conserva los contenedores. Para retirar los contenedores y la red del proyecto, ejecutar `almacen_lab down` cuando se haya terminado con sus datos. Para retirar también los volúmenes de prueba, usar `almacen_lab down --volumes` únicamente si se pueden descartar. Storj, SeaweedFS, OSS y la máquina virtual de Ceph tienen sus propios procedimientos de apagado. Las imágenes descargadas y la caché de construcción permanecen disponibles.

Para recuperar una sesión, consultar `docker compose ls -a`, localizar el archivo generado y volver a definir `LAB_STORAGE` y la función de la sección 5.2. Si el directorio temporal desapareció, extraer otra vez el YAML. Conservar el mismo nombre de proyecto para gestionar los contenedores de esa instalación.

### 8.2. Siguiente paso recomendado

Primero validar S3 y MinIO con un bucket local. Después ejecutar las pruebas sobre vsftpd y Azurite, preparar el cliente de GCS y aislar las incompatibilidades del emulador OSS. Incorporar IPFS y HDFS una vez consolidada esa base.

Cuando las recetas estén comprobadas, la propuesta es trasladar el bloque de Compose a `compose.test.yaml`, documentar las variables en `.env.test.example` y organizar la preparación de servicios en `tests/infrastructure/`. Los futuros objetivos `make test-env-up`, `make test-env-status`, `make test-integration-local` y `make test-env-down` podrían automatizar la operación. Esos archivos y objetivos siguen siendo propuestas. Este informe contiene la configuración necesaria para empezar sin depender de ellos.

### 8.3. Registro de nuevas ejecuciones

Anotar la fecha, el commit, el servicio, la versión o digest de la imagen, el comando ejecutado y el resultado. Separar las pruebas que pasaron, las que fallaron y las omitidas. Si hay fallos, distinguir entre un problema de arranque o conectividad, una limitación del emulador y un defecto del cliente. Evitar copiar credenciales, cabeceras de autorización o URL firmadas en el registro.

| Fecha      | Servicio                                         | Verificación                                           | Resultado o siguiente paso                                                                         |
| ---------- | ------------------------------------------------ | ------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| 2026-12-18 | Núcleo, auxiliares, FS, Memory, TAR y firma OSS | Pruebas Go con detector de carreras                     | Satisfactorias en el alcance de la sección 3.                                                     |
| 2026-12-18 | OSS Emulator 1.0.0                               | Suite de integración con bucket temporal               | Resultado parcial. Reproducir primero `HEAD ?objectMeta` y mantener separado el ciclo multipart. |
| 2026-12-18 | Laboratorio Compose                              | Validación local del archivo y consulta de manifiestos | Pendientes la construcción de MinIO y las pruebas de ejecución de los contenedores.              |

### 2026-12-18 · Ejecución local tras las primeras correcciones

Revisión de partida `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062` con los cambios locales de la [primera ejecución de la auditoría](AUDITORIA-API.md#2026-12-18--primera-ejecución-sin-instalaciones). Se usaron Go 1.27.1 en Linux amd64, CGO, los módulos ya disponibles en caché y `GOPROXY=off`. No hubo instalaciones, contenedores ni acceso a cuentas reales.

La tabla cuenta las pruebas y subpruebas individuales que Go registró con `pass` o `skip`, incluidos los grupos que contienen subpruebas. Se excluyen los paquetes sin archivos de prueba y las repeticiones de diagnóstico. Las suites de Go para Linux se ejecutaron con `-mod=readonly -count=1 -race`. El registro JSON permitió separar las omisiones de los resultados satisfactorios.

| Grupo                 |       Pasaron |    Fallaron |    Omitidas | Procedimiento                                                                                                                                       |
| --------------------- | ------------: | ----------: | ----------: | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Núcleo y auditoría  |            81 |           0 |           5 | `STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...`. Las comprobaciones por módulo heredan el detector de carreras. |
| Credential y Endpoint |            57 |           0 |           0 | Sección 3, con 9 y 48 resultados respectivamente.                                                                                                  |
| Memory                |            49 |           0 |           0 | Sección 3, incluidas las pruebas de los adaptadores de archivos.                                                                                   |
| FS                    |           155 |           0 |           0 | Sección 3 con `STORAGE_FS_INTEGRATION_TEST=on`.                                                                                                  |
| TAR                   |             7 |           0 |           0 | Sección 3 con archivos temporales.                                                                                                                 |
| S3                    |             4 |           0 |           0 | `go test -mod=readonly -count=1 -race .` en `services/s3`. Solo configuración, capacidades y operaciones deshabilitadas.                       |
| FTP                   |             1 |           0 |           0 | `go test -mod=readonly -count=1 -race -run '^TestStorageFeatures$' .` en `services/ftp`, con inicio de sesión simulado en loopback.            |
| Firma OSS             |             1 |           0 |           0 | Sección 3, firma de escritura calculada localmente.                                                                                                |
| OSS Emulator 1.0.0    |            25 |           0 |           0 | Filtro de la sección 4.2 con `-race -json`, puerto efímero y almacenamiento temporal.                                                           |
| **Total Linux** | **380** | **0** | **5** | El filtro de OSS selecciona expresamente el subconjunto compatible.                                                                                 |

La comprobación general de `Storage` omitió Azure Files, FTP, HDFS, IPFS y Storj porque sus constructores requieren un servidor o un permiso de acceso. FTP se verificó por separado con una simulación. La prueba no cubre el canal de datos. En los cinco proveedores sin implementación se comprobó la devolución controlada de `ErrNotImplemented`. No se probaron transferencias en esos proveedores.

En OSS se aisló además la consulta de metadatos sobre un mismo objeto temporal. `PUT` y `HEAD` devolvieron HTTP 200. `HEAD ?objectMeta` devolvió HTTP 400, como en la sección 4. El filtro excluyó las operaciones incompatibles y no se repitió la suite completa. Las instancias del emulador se detuvieron al terminar.

Los 27 proveedores compilaron individualmente con `go build -buildvcs=false -mod=readonly ./...`. Se verificó con `go vet` el comando de auditoría, el registro de servicios, los tipos, los adaptadores, FS, Memory y TAR. La matriz se generó dos veces con resultados idénticos.

También pasaron dos pruebas de FS en JavaScript con Node.js 24.12.0, fuera del recuento de Linux y sin detector de carreras. El siguiente comando reproduce la ejecución desde la raíz.

```bash
(cd services/fs && GOOS=js GOARCH=wasm go test -mod=readonly -count=1 \
  -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" -run '^Test(JSList|WriteOffset)$' .)
```

### 2026-12-18 · F2.2 · Pruebas de configuración mediante mapas

Sobre `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062` y los cambios locales de la auditoría, se usó Go 1.27.5 en Linux amd64 con `GOPROXY=off`. No se instalaron dependencias ni se usaron cuentas o servidores externos. Los 27 proveedores y `services/example` compilaron por separado con `go build -buildvcs=false -mod=readonly ./...`. Dos generaciones consecutivas produjeron los mismos 29 archivos, incluida la fábrica de referencia de `definitions/tests`. Se respetó el formato previo de OSS.

| Grupo                                                              |       Pasaron |    Fallaron |    Omitidas |
| ------------------------------------------------------------------ | ------------: | ----------: | ----------: |
| Núcleo, generador y auditoría                                    |           117 |           0 |           5 |
| FS con integración local, última ejecución                      |           156 |           0 |           0 |
| Memory y TAR                                                       |            56 |           0 |           0 |
| S3 local                                                           |             7 |           0 |           0 |
| Kodo y QingStor, pruebas de tipos                                  |             2 |           0 |           0 |
| Firma OSS local                                                    |             1 |           0 |           0 |
| **Total de pruebas y subpruebas en las ejecuciones finales** | **339** | **0** | **5** |

Las 27 pruebas de `FromMap` pasaron, incluso en los módulos sin constructor operativo. Las cinco omisiones corresponden únicamente a la apertura de `Storage` en Azure Files, FTP, HDFS, IPFS y Storj, que requiere servicios o credenciales adicionales. La matriz de operaciones regenerada coincidió con el CSV anterior.

**Incidencia independiente.** En la primera ejecución de FS falló `TestStorage/TestList/TestListWithoutListMode`. La [preparación del listado](tests/storager_list.go#L40) puede elegir cero objetos con `rand.Intn(16)`, de modo que ninguna escritura crea el directorio. Al repetir ese caso 100 veces en una copia limpia del commit de referencia con `GODEBUG=randautoseed=0`, se reprodujo el fallo cinco veces. La suite completa pasó al repetirla en el árbol de trabajo. Se dejó la prueba de listados sin cambios.

Para reproducir las verificaciones de F2.2 desde la raíz, usar una caché de módulos ya preparada.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
for modulo in fs memory tar; do
  (cd "services/$modulo" && STORAGE_FS_INTEGRATION_TEST=on go test -mod=readonly -race -count=1 -json ./...)
done
(cd services/s3 && go test -mod=readonly -race -count=1 -json .)
for modulo in kodo qingstor; do
  (cd "services/$modulo" && go test -mod=readonly -race -count=1 -json -run '^TestFactoryMap' .)
done
(cd services/oss && go test -mod=readonly -race -count=1 -json -run '^TestQuerySign' .)
```

### 2026-12-18 · F2.3 · Pruebas de cadenas de conexión

Se trabajó sobre `bef23d6` en `maintenance/api-audit`, con Go 1.27.5 en Linux amd64 y `GOPROXY=off`. Se usó la caché de módulos existente, sin instalaciones, cuentas ni servidores externos. Compilaron por separado los 27 proveedores y el ejemplo. Se verificó por SHA-256 que dos generaciones consecutivas produjeron los mismos 29 archivos, incluida la fábrica de referencia. La matriz regenerada coincidió con `docs/README/API-MATRIX.csv`.

| Grupo con detector de carreras          |       Pasaron |    Fallaron |    Omitidas |
| --------------------------------------- | ------------: | ----------: | ----------: |
| Núcleo, generador y auditoría         |           174 |           0 |           5 |
| FS con integración local               |           157 |           0 |           0 |
| Memory y TAR                            |            56 |           0 |           0 |
| S3 local                                |             8 |           0 |           0 |
| OSS, Kodo y QingStor                    |             6 |           0 |           0 |
| **Total de pruebas y subpruebas** | **401** | **0** | **5** |

Pasaron las pruebas de `FromString` y `FromMap` en los 27 proveedores. Las omisiones se limitan a la apertura de almacenamiento en Azure Files, FTP, HDFS, IPFS y Storj. Se comprobaron los dos constructores de S3 con datos ficticios, la configuración de OSS, una escritura en un directorio temporal de FS y el acceso a un archivo TAR local.

Además, se extrajeron 31 cadenas de las fichas de los 22 proveedores con implementación. Todas fueron aceptadas por `NewFactoryFromString` en el módulo correspondiente. Esta comprobación cubre el análisis de las cadenas. La autenticación y las operaciones remotas quedan fuera de su alcance. Las cinco fichas restantes describen interfaces previstas para proveedores aún sin implementar.

Para reproducir las pruebas se usaron los comandos de F2.2 para la raíz, FS, Memory, TAR y S3. Se ampliaron los filtros de las demás pruebas y se ejecutó una prueba de entradas generadas automáticamente, con 1 438 630 ejecuciones en 15 segundos sin fallos.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
for modulo in kodo qingstor; do
  (cd "services/$modulo" && go test -mod=readonly -race -count=1 -json -run '^TestFactory' .)
done
(cd services/oss && go test -mod=readonly -race -count=1 -json -run '^Test(QuerySign|FactoryString)' .)
go test -mod=readonly -run '^$' -parallel=4 -fuzz '^FuzzConnectionString$' -fuzztime=15s ./services
go vet -mod=readonly ./services ./definitions ./definitions/tests ./internal/cmd/audit
```

### 2026-12-18 · F2.4 · Pruebas de opciones predeterminadas

Se usó Go 1.27.5 en Linux amd64 con `GOPROXY=off`, sobre `2eea3c2` en `maintenance/api-audit`. No se instalaron dependencias ni se usaron cuentas o servidores externos. Compilaron los 27 proveedores y `services/example` por separado. Dos generaciones consecutivas produjeron los mismos 31 archivos según SHA-256. Se incluyeron los 28 módulos, la fábrica de referencia, los pares globales y los tipos de las operaciones.

| Grupo con detector de carreras          |       Pasaron |    Fallaron |    Omitidas |
| --------------------------------------- | ------------: | ----------: | ----------: |
| Núcleo, generador y auditoría         |           203 |           0 |           5 |
| FS con integración local               |           157 |           0 |           0 |
| Memory y TAR                            |            57 |           0 |           0 |
| S3 local                                |            12 |           0 |           0 |
| OSS, Kodo y QingStor                    |             9 |           0 |           0 |
| **Total de pruebas y subpruebas** | **438** | **0** | **5** |

Las 27 fábricas pasaron las comprobaciones de los dos grupos de opciones por pares y por mapa. Para cada constructor operativo que pudo ejecutarse se verificó también que la instancia recibiera las opciones. Solo se omitió abrir almacenamiento en Azure Files, FTP, HDFS, IPFS y Storj. CephFS, OCIOS, US3, WebDAV y ZIP siguen sin implementar el almacenamiento y se comprobó su error esperado.

- En [S3](services/s3/defaults_test.go), un cliente HTTP de prueba capturó las solicitudes que el SDK había serializado y firmado. Se comprobaron el propietario esperado en dos operaciones de borrado, la clase de almacenamiento, el tipo de contenido, las cabeceras SSE-KMS y SSE-C, las firmas y la precedencia de los valores explícitos. Se probó el almacenamiento obtenido con `Service.Get` y el uso concurrente de una lista de pares con capacidad sobrante.
- En Memory se verificaron la creación de directorios, el tamaño de lectura y los callbacks. En OSS se verificó el tipo de contenido de una solicitud firmada, en Kodo la política y el tipo de contenido de la subida, y en QingStor la entrada del SDK para PUT.
- Las comprobaciones de solicitudes se limitaron a los casos indicados. La compilación y las pruebas de las fábricas de los demás proveedores no acreditan el comportamiento de sus servicios remotos.

Se reutilizaron los comandos de prueba de F2.2 y los filtros de F2.3 para OSS, Kodo y QingStor. Se compilaron los ejemplos actualizados de opciones predeterminadas dentro del módulo S3 con los imports correspondientes. La matriz regenerada coincidió con el CSV versionado. También pasaron las siguientes verificaciones.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
go vet -mod=readonly ./services ./definitions ./definitions/tests ./internal/cmd/audit ./types ./pairs
(cd services/s3 && go test -mod=readonly -count=1 -race -run '^Test(Default|CustomerKey|SharedOptions)' .)
git diff --check
```

### 2026-12-18 · F2.5 · Pruebas de iteradores y reanudación

Se trabajó sobre `9880b25` en `maintenance/api-audit`, con Go 1.27.5 en Linux amd64 y `GOPROXY=off`. Se usó la caché de módulos existente, sin instalaciones ni cuentas externas. Compilaron por separado los 27 proveedores y `services/example`. La segunda generación de `types/iterator.generated.go` produjo un archivo idéntico y la matriz de operaciones coincidió con el CSV versionado.

| Grupo con detector de carreras                                     |       Pasaron |    Fallaron |    Omitidas |
| ------------------------------------------------------------------ | ------------: | ----------: | ----------: |
| Núcleo, generador y auditoría                                    |           207 |           0 |           5 |
| FS con integración local                                          |           158 |           0 |           0 |
| Memory y TAR                                                       |            57 |           0 |           0 |
| FTP y HDFS                                                         |            13 |           0 |           0 |
| OneDrive y USS                                                     |             4 |           0 |           0 |
| S3 local                                                           |            15 |           0 |           0 |
| OSS, Kodo y QingStor                                               |             9 |           0 |           0 |
| **Total de pruebas y subpruebas en las ejecuciones finales** | **463** | **0** | **5** |

La auditoría omitió la apertura de almacenamiento en Azure Files, FTP, HDFS, IPFS y Storj por requerir servicios o credenciales adicionales. Las pruebas específicas de FTP y HDFS usaron un servidor de prueba en `127.0.0.1` y un lector de directorio en memoria, respectivamente. FTP reanudó el listado después de la décima entrada de trece. HDFS conservó los datos recibidos junto con `io.EOF` y cerró el lector al terminar o fallar.

En FS se comparó el resto de un listado de 380 archivos de un subdirectorio desde cuatro posiciones. La primera ejecución de la suite reprodujo la incidencia de F2.2 en `TestStorage/TestList/TestList`. La [preparación de la prueba](tests/storager_list.go) garantiza ahora al menos una escritura. `TestListEmptyDir` conserva la cobertura del directorio vacío. La suite de listados pasó 100 veces seguidas. Fuera del recuento de Linux se ejecutaron las pruebas de listado y reanudación en WebAssembly con Node.js. Para Windows amd64 solo se compiló el binario de pruebas.

En OneDrive, USS y S3 se inyectaron respuestas HTTP en los clientes de los SDK. Se verificaron los marcadores entre páginas, el recorrido de subdirectorios de USS y el avance de las cargas multiparte de S3. Antes de la corrección, S3 aceptaba una página truncada sin marcador y reutilizaba los marcadores de la solicitud de cargas multiparte. Estas comprobaciones locales no cubren la integración remota.

Se reutilizaron los comandos de F2.2 para la raíz, FS, Memory, TAR y S3 y los filtros de F2.3 para OSS, Kodo y QingStor. Las verificaciones adicionales se reproducen desde la raíz con los siguientes comandos.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
for modulo in hdfs onedrive uss; do
  (cd "services/$modulo" && go test -mod=readonly -race -count=1 -json .)
done
(cd services/ftp && go test -mod=readonly -race -count=1 -timeout=20s .)
(cd services/fs && STORAGE_FS_INTEGRATION_TEST=on go test -mod=readonly -race -count=100 -run '^TestStorage$/^TestList$' ./tests)
(cd services/fs && GOOS=js GOARCH=wasm go test -mod=readonly -count=1 \
  -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" -run '^Test(JSList|ResumeDirectory)$' .)
(cd services/fs && GOOS=windows GOARCH=amd64 go test -c -mod=readonly -o "$(mktemp -d)/fs.exe" .)
go vet -mod=readonly ./types ./definitions ./tests
git diff --check
```

### 2026-12-18 · Línea base de integración de las secciones 6.1 a 6.7

Se ejecutaron los módulos de `576fff4` con Go 1.27.5 en Linux amd64 y los siete servidores del proyecto Compose `gostorage-lab`. Se usaron las imágenes de la sección 5.2, incluida la compilación local de MinIO (`d05a230ea768`). Se reutilizaron los servidores en ejecución y los recursos `gostorage-test`. Para repetir las pruebas, definir las variables de cada bloque de la sección 6 y ejecutar `GOPROXY=off go test -mod=readonly -race -count=1 -timeout=180s -json ./tests` en el módulo correspondiente. El recuento incluye las pruebas principales y las subpruebas, por lo que un único defecto puede producir varios fallos.

| Módulo y servidor             |       Pasaron |     Fallaron |    Omitidas |
| ------------------------------ | ------------: | -----------: | ----------: |
| S3 con MinIO                   |            26 |            6 |           0 |
| MinIO                          |            27 |            0 |           1 |
| Azure Blob con Azurite 3.35.0  |            29 |            0 |           0 |
| GCS con fake-gcs-server 1.52.3 |             0 |           10 |           0 |
| FTP con vsftpd                 |            18 |            9 |           0 |
| IPFS con Kubo 0.43.1           |            30 |            0 |           0 |
| HDFS con Hadoop 3.4.1          |            23 |            6 |           0 |
| **Total inicial**        | **153** | **31** | **1** |

- S3 sufrió una desreferencia de puntero nulo en `Stat`, `CreateDir`, `CreateLink` y `CreateMultipart` al faltar `BucketKeyEnabled` en la respuesta. El cliente MinIO omitió el listado de un directorio vacío porque carece de `CreateDir`.
- Azurite aceptó el nombre `devstoreaccount1.blob.localhost`. En GCS se verificó por HTTP que existía el bucket, pero la construcción del cliente falló al interpretar la credencial vacía antes de enviar solicitudes. Los errores posteriores de la suite derivan de esa inicialización fallida.
- FTP devolvió cero bytes después de escrituras exitosas. Al escribir sucesivamente en el mismo directorio, el cliente intentó crearlo de nuevo y vsftpd respondió 550.
- HDFS tenía un DataNode activo y accesible, con el NameNode fuera del modo seguro. Se observaron rutas de listado sin el directorio solicitado y un cierre de escritura con `replication in progress`.
- En IPFS se cargó la muestra de la sección 6.5 y se recuperó desde el gateway. En WebDAV, rclone 1.70.3 respondió 207 a `PROPFIND`, 201 al crear un archivo temporal, 200 al leerlo, 204 al borrarlo y 404 al volver a consultarlo. Se verificó el contenido. WebDAV queda fuera del recuento de Go porque su constructor devuelve `types.ErrNotImplemented`.

### 2026-12-18 · Integración de GCS con fake-gcs-server

Tras adaptar la autenticación, 17 pruebas y subpruebas pasaron y 11 fallaron en el servidor original. Se aisló el problema con un objeto temporal. La lectura JSON devolvió 200, mientras que la ruta de lectura del SDK devolvió 404 con el host local y 200 con el host público predeterminado del emulador. El backend de archivos respondió 404 al consultar un directorio recién creado con nombre terminado en `/`.

Se probó por separado la misma imagen 1.52.3 con `-backend memory` y `-public-host 127.0.0.1:14443`, ajustando el puerto de la sección 6.3 a 14443. **Pasaron las 28 pruebas y subpruebas de integración** con `-race`. Se retiró el contenedor temporal y se conservó el servidor original. Las pruebas del módulo comprueban la ausencia de la cabecera de autorización en el emulador, el rechazo de destinos externos sin credenciales y la inicialización habitual con credenciales de prueba.

### 2026-12-18 · Metadatos opcionales de S3 con MinIO

La prueba local `TestOptionalEncryptionMetadata` reprodujo el fallo de la línea base sin servidor. Se corrigió la lectura del indicador opcional de clave de bucket en las cuatro operaciones afectadas. `Stat` conserva el valor de cifrado devuelto por el servidor y tolera respuestas sin longitud. Se comprobaron respuestas con y sin cabeceras de cifrado en el módulo y se repitió la sección 6.1 contra el mismo MinIO. **Pasaron las 32 pruebas y subpruebas de S3** con detector de carreras. La integración con MinIO no acredita el funcionamiento de KMS en AWS.

### 2026-12-18 · Listados y cierre de escrituras en HDFS

Se repitió la sección 6.6 contra Hadoop 3.4.1. **Pasaron las 29 pruebas y subpruebas de HDFS en tres ejecuciones consecutivas** con `-race`. El listado y el token de reanudación conservan el subdirectorio solicitado. El identificador incluye también el nombre de la entrada. El cliente reintenta el cierre únicamente cuando el SDK devuelve `hdfs.ErrReplicating`. La espera acumulada está limitada a 1,27 segundos y admite cancelación. Las pruebas del módulo simulan el error transitorio, la cancelación y un fallo permanente.

### 2026-12-18 · F4.7 · Directorios y escrituras de FTP

Tras corregir la creación de directorios y la cuenta de bytes escritos, **pasaron las 29 pruebas y subpruebas** de la sección 6.4 con vsftpd y `-race`. Se incluyeron la suite común de directorios y una prueba de subdirectorios con dos archivos que comprueba conflictos de nombre, el borrado rechazado y la reanudación del listado. También pasaron las dos pruebas del módulo con el servidor simulado. La segunda generación produjo el mismo archivo y la única operación que cambió en la matriz fue `ftp,Storage,CreateDir`.

### 2026-12-18 · F2.6 · Constructores e integración

Sobre `45a9f65` se ejecutaron dos generaciones de los 28 módulos de servicio y de la fábrica de referencia de `definitions/tests`. Coincidieron los 29 archivos por SHA-256 y compilaron los 27 proveedores y el ejemplo. La matriz registra 68 cambios en los resultados de `NewServicer`, cuatro por cada proveedor sin operaciones de servicio. Pasaron `go vet -mod=readonly ./services ./definitions ./internal/cmd/audit ./definitions/tests ./types ./tests` y las comprobaciones de diferencias.

En la raíz, `STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...` contabilizó 207 pruebas y subpruebas aprobadas y cinco aperturas de almacenamiento omitidas por la sonda sin servidores. FTP, HDFS e IPFS se probaron aparte en el laboratorio. Azure Files y Storj siguen fuera de este entorno. En FS, Memory y TAR pasaron 158, 50 y 7 pruebas y subpruebas locales, respectivamente.

Se repitió la línea base con las correcciones y el detector de carreras. GCS usó la instancia temporal en memoria de la sección 6.3 con el puerto 14443. Los otros seis módulos usaron los contenedores originales.

| Módulo                         |       Pasaron |    Fallaron |    Omitidas |
| ------------------------------- | ------------: | ----------: | ----------: |
| S3                              |            32 |           0 |           0 |
| MinIO                           |            27 |           0 |           1 |
| Azure Blob                      |            29 |           0 |           0 |
| GCS                             |            28 |           0 |           0 |
| FTP                             |            29 |           0 |           0 |
| IPFS                            |            30 |           0 |           0 |
| HDFS                            |            29 |           0 |           0 |
| **Total de integración** | **204** | **0** | **1** |

Se omitió únicamente `TestStorage/TestList/TestListEmptyDir` en MinIO porque el adaptador no declara `CreateDir`. El recuento actual incluye dos pruebas nuevas de FTP. GCS pudo ejecutar las subpruebas que antes fallaban al crear el cliente.

### 2026-12-18 · F3.5 · OneDrive y USS

Sin instalaciones ni credenciales externas, se reprodujeron los dos defectos de lectura de la sección 7 de la auditoría. Tras las correcciones pasaron seis pruebas de OneDrive y seis de USS con detector de carreras. Se simularon los clientes y se usaron servidores HTTP de bucle local para las transferencias de OneDrive. Se comprobaron los ejemplos de inicialización mediante cadenas con credenciales ficticias. No se verificaron cuentas reales ni los límites de los servicios remotos.

Las pruebas incluyen respuestas parciales, servidores que ignoran el rango, fin de archivo, cancelación, callbacks, errores de escritura y cierre, fragmentos leídos de un byte en un byte, entradas truncadas y objetos vacíos. La raíz contabilizó 218 pruebas y subpruebas aprobadas y las cinco omisiones de la sonda de constructores. Se compilaron los 28 módulos de servicio y se regeneró la matriz. Los únicos cambios del CSV frente a F2.6 fueron las cuatro declaraciones documentales de multipart en USS.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
go vet -mod=readonly ./pkg/headers ./pkg/iowrap
(cd services/onedrive && go test -mod=readonly -race -count=1 -timeout=30s -json . && go vet -mod=readonly . ./tests)
(cd services/uss && go test -mod=readonly -race -count=1 -json ./... && go vet -mod=readonly ./...)
(cd services/qingstor && go test -mod=readonly -race -count=1 -run '^TestFactory' .)
```

### 2026-12-18 · F4.1 · S3

Se reutilizó MinIO en `127.0.0.1:9000` y el bucket `gostorage-test` sin instalaciones ni cambios en Compose. Con las variables de S3 de la sección 6.1 pasaron 25 pruebas y subpruebas del paquete y 36 de integración, sin omisiones. En la raíz pasaron 218, con las cinco omisiones de la sonda de constructores. La regeneración de S3 fue reproducible y `go vet` terminó sin errores.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(cd services/s3 && go generate -mod=readonly ./... && gofmt -w generated.go && go vet -mod=readonly ./...)
(cd services/s3 && go test -mod=readonly -race -count=1 -timeout=180s -json ./...)
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

MinIO verificó la copia y la reanudación por prefijo y directorio sobre 201 objetos temporales con páginas de hasta 200. También aceptó una subida de parte firmada y devolvió el mismo ETag al listar las partes. La reanudación entre páginas multipart se probó mediante respuestas XML simuladas. Las opciones de región, cifrado y clase se verificaron en solicitudes generadas por el SDK, sin contactar con AWS.

En una sonda temporal independiente del adaptador se ejecutó un `DELETE` de objeto firmado con `PresignDeleteObject`, caducidad de 60 segundos y cabeceras firmadas `host` y `x-amz-content-sha256`. MinIO respondió con HTTP 204 y la consulta posterior confirmó la ausencia del objeto. La cancelación firmada de una carga sigue pendiente de F6.2.

### 2026-12-18 · F4.2 · OBS

Se usaron el SDK de Huawei v3.23.9 y MinIO en el laboratorio de la sección 6.1. No se instalaron dependencias ni se modificó Compose. Con Go 1.27.5 y el detector de carreras pasaron 19 pruebas y subpruebas locales y 28 de integración. Se omitió únicamente `TestStorage/TestList/TestListEmptyDir` porque el adaptador no declara `CreateDir`. En la raíz pasaron 218 pruebas y subpruebas con las cinco omisiones habituales de la sonda de constructores.

Las [pruebas de lectura](services/obs/read_test.go) utilizan un transporte HTTP simulado para comprobar rangos, errores de escritura y cierre, cancelación y llamadas de seguimiento. Las [pruebas multipart](services/obs/multipart_test.go) cubren la paginación, los límites, las respuestas incompletas y el estado de la sesión cuando falla la confirmación. Se ejecutaron tres veces, sin red. La regeneración produjo código idéntico y `go vet` terminó sin errores.

La primera integración detectó HTTP 400 al duplicar el prefijo en rutas absolutas y HTTP 411 al enviar objetos vacíos. Tras corregirlos pasaron las suites compartidas. La [prueba de dos partes](services/obs/tests/multipart_test.go) recuperó la carga por ID, confirmó partes presentadas en orden inverso y leyó cinco bytes a ambos lados de la unión. También comprobó que cancelar dos veces una segunda carga conserva la versión publicada.

MinIO ejercitó las solicitudes reales del adaptador Go de OBS. Queda pendiente comprobar con Huawei Cloud la autenticación del proveedor, las políticas de acceso, las clases de almacenamiento y los límites efectivos de las partes.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(cd services/obs && go generate -mod=readonly ./... && gofmt -w generated.go && go vet -mod=readonly ./...)
(cd services/obs && go test -mod=readonly -race -count=3 .)
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

### 2026-12-18 · F4.3 · Azure Blob

Se reutilizaron Azurite 3.35.0 en `127.0.0.1:10000` y el contenedor `gostorage-test`, sin instalaciones ni cambios en Compose. Con Go 1.27.5, el detector de carreras y las variables de la sección 6.2 pasaron 11 pruebas y subpruebas del paquete y 34 de integración, sin omisiones. Las pruebas del paquete se repitieron tres veces, sin red. En la raíz pasaron 218, con las cinco omisiones de la sonda de constructores. La regeneración produjo código idéntico, la matriz coincidió y `go vet` terminó sin errores.

Las [pruebas del paquete](services/azblob/transfer_test.go) simulan el pipeline del SDK. Cubren estos casos:

- Una copia en `pending` que termina en `success`, `failed` o `aborted`, la sustitución por otra copia y la cancelación durante la espera.
- Formato y validación de los nombres temporales y de los identificadores de bloque.
- Límites de índice, tamaño y MD5.
- Una publicación fallida que conserva la sesión.
- La ocultación del prefijo temporal en los listados.

Las [pruebas de integración](services/azblob/tests/transfer_test.go) añaden las suites compartidas `Copier` y `Multiparter` y tres casos específicos:

- Copia con caracteres especiales, origen ausente y conservación del tipo de contenido.
- Dos cargas simultáneas sobre la misma clave. Se cancela dos veces una de ellas y se conserva la versión publicada. La otra se recupera con un cliente nuevo a partir de la clave y el ID, y se confirma con las partes en orden inverso.
- Una carga de una sola parte vacía.

Al terminar se consultó el contenedor con Azure CLI y quedaron cero blobs bajo `.go-storage-multipart-v1/`.

Azurite ejercitó las solicitudes reales del adaptador. Queda pendiente comprobar con una cuenta de Azure la aceptación de bloques vacíos, las claves de cifrado del cliente, las clases de acceso, las reglas de ciclo de vida y el tiempo de las copias de blobs grandes. Esas comprobaciones se solicitan en la [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(cd services/azblob && go generate -mod=readonly ./... && gofmt -w generated.go && go vet -mod=readonly ./...)
(cd services/azblob && go test -mod=readonly -race -count=3 .)
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
almacen_lab run --rm azcli storage blob list --container-name gostorage-test \
  --prefix .go-storage-multipart-v1/ --connection-string "$conexion" --query "length(@)" -o tsv
```

### 2026-12-18 · F4.4 · GCS

El contenedor `gcs` del proyecto `gostorage-lab` seguía con el comando anterior, sin `-backend memory` ni `-public-host`. No se modificó. Como en la [integración de GCS](#2026-12-18--integración-de-gcs-con-fake-gcs-server), se levantó un contenedor temporal de fake-gcs-server 1.52.3 en el puerto 14443, con la configuración de la sección 5.2, y se creó el bucket `gostorage-test`. Para repetir la ejecución, usar `STORAGE_EMULATOR_HOST=http://127.0.0.1:14443` con las demás variables de la sección 6.3.

```bash
docker run --rm -d --name gostorage-f44-gcs -p 127.0.0.1:14443:4443 \
  fsouza/fake-gcs-server:1.52.3 -scheme http -backend memory \
  -external-url http://127.0.0.1:14443 -public-host 127.0.0.1:14443
curl -fsS -X POST -H 'Content-Type: application/json' -d '{"name":"gostorage-test"}' \
  'http://127.0.0.1:14443/storage/v1/b?project=gostorage-lab'
```

Antes de los cambios pasaban 28 pruebas y subpruebas de integración y 2 del paquete. Con Go 1.27.5 y el detector de carreras pasaron después 36 de integración y 7 del paquete, sin omisiones. Las pruebas del paquete se repitieron tres veces. En la raíz pasaron 218, con las cinco omisiones de la sonda de constructores. La regeneración produjo código idéntico y `go vet` terminó sin errores. Al terminar no quedaban objetos bajo `.go-storage-multipart-v1/`.

Las [pruebas de integración](services/gcs/tests/transfer_test.go) añaden las suites compartidas `Copier` y `Multiparter` y estos casos:

- Copia con caracteres especiales, origen ausente y conservación del tipo de contenido.
- Escritura con una fuente más corta que el tamaño declarado, que no publica el objeto.
- Listados por prefijo y por directorio de 201 objetos sin repeticiones.
- Dos cargas sobre la misma clave. Se rechazan una parte ajena y una parte reemplazada. Se cancela dos veces una carga y se conserva la versión publicada. La otra se recupera con un cliente nuevo y se confirma con las partes en orden inverso.
- Setenta partes escritas en orden inverso, que requieren composiciones intermedias.
- Una carga de una sola parte vacía con el tipo predeterminado.

Las [pruebas del paquete](services/gcs/transfer_test.go) usan un servidor HTTP local. Comprueban el valor de `md5Hash` enviado, que una fuente corta o un MD5 inválido no generan solicitudes, la validación de índices, tamaños y partes, los nombres temporales y un listado de dos páginas con token. Se verificó que la prueba de paginación falla si cada página vuelve a crear el iterador.

Durante la ejecución se comprobaron por HTTP cuatro limitaciones de fake-gcs-server 1.52.3:

- Acepta un `md5Hash` que no coincide con el contenido.
- Ignora `generation` e `ifGenerationMatch` de las fuentes de Compose.
- Con `maxResults` recorta la respuesta sin devolver `nextPageToken`.
- Al componer sobre un objeto existente conserva su tipo de contenido anterior.

Las pruebas de integración evitan depender de esos comportamientos. Queda pendiente comprobar con un proyecto de Google Cloud la autenticación, el rechazo de MD5, la generación fijada en Compose, las clases de almacenamiento, las reglas de ciclo de vida y los cargos de las partes temporales. Esas comprobaciones se solicitan en la [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(cd services/gcs && go generate -mod=readonly ./... && gofmt -w generated.go && go vet -mod=readonly ./...)
(cd services/gcs && go test -mod=readonly -race -count=3 .)
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
curl -s 'http://127.0.0.1:14443/storage/v1/b/gostorage-test/o?prefix=.go-storage-multipart-v1/'
docker stop gostorage-f44-gcs
```

### 2026-12-19 · F4.5 · MinIO

Se reutilizaron MinIO en `127.0.0.1:9000` y el bucket `gostorage-test`, sin instalaciones ni cambios en Compose. Antes de los cambios pasaban 27 pruebas y subpruebas de integración, con una omisión. Con Go 1.27.5, el detector de carreras y las variables de la sección 6.1 pasaron después 31 de integración y 2 del paquete. Se mantuvo la omisión de `TestStorage/TestList/TestListEmptyDir`, porque el adaptador no declara `CreateDir`. Las pruebas del paquete se repitieron tres veces. En la raíz pasaron 218, con las cinco omisiones de la sonda de constructores. La regeneración produjo código idéntico y `go vet` terminó sin errores.

Las [pruebas de integración](services/minio/tests/transfer_test.go) añaden la suite compartida `Multiparter` y estos casos:

- Escrituras con una fuente corta, con MD5 válido, con MD5 que no coincide y con MD5 mal formado. Ninguna escritura rechazada publica ni reemplaza el objeto.
- Dos cargas sobre la misma clave. Una rechaza una parte corta y una parte con MD5 que no coincide. Se cancela dos veces y se conserva la versión publicada. La otra se recupera con un cliente nuevo, se confirma con una primera parte de 5 MiB y una segunda de 4 bytes en orden inverso, y se lee a ambos lados de la unión.
- Una carga con dos partes de 2 bytes. Completarla falla y la sesión sigue abierta. Después se completa solo con la primera parte.

Las [pruebas del paquete](services/minio/transfer_test.go) comprueban las características, los límites, las rutas absolutas y que una entrada inválida no envía solicitudes.

Una prueba temporal comprobó que el servidor lista una carga pendiente con la clave exacta del objeto, pero no con los prefijos `dir/`, `dir/k` ni la cadena vacía. Al terminar quedaban ocho cargas pendientes en el bucket, todas iniciadas a las 01:43 UTC, antes de esta sesión. Coinciden con la línea base inicial de S3, cuando `CreateMultipart` fallaba con un puntero nulo. Las ejecuciones de F4.5 no dejaron cargas pendientes. Para retirar las antiguas, cancelarlas con `s3api abort-multipart-upload`.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(cd services/minio && go generate -mod=readonly ./... && gofmt -w generated.go && go vet -mod=readonly ./...)
(cd services/minio && go test -mod=readonly -race -count=3 .)
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
almacen_lab run --rm aws --endpoint-url http://minio:9000 \
  s3api list-multipart-uploads --bucket gostorage-test --query 'Uploads[].[Key,Initiated]' --output text
```

### 2026-12-19 · F4.6 · COS

COS no tiene emulador en el laboratorio y no se instaló nada. Antes de los cambios, el módulo no tenía pruebas del paquete y sus tres pruebas de integración se omitían sin credenciales. Las [pruebas del paquete](services/cos/transfer_test.go) levantan un servidor `httptest` en memoria que responde a `PUT`, `PUT Object - Copy`, `APPEND Object`, `GET`, `HEAD`, `DELETE` y al listado de objetos. Devuelve las sumas `x-cos-hash-crc64ecma` y `x-cos-content-sha1` que verifica el SDK. Con Go 1.27.5 y el detector de carreras pasaron seis pruebas del paquete en tres repeticiones. Las cinco de integración, dos de ellas nuevas, siguen omitidas sin cuenta. En la raíz pasaron 218, con las cinco omisiones de la sonda de constructores. La regeneración produjo código idéntico y `go vet` terminó sin errores.

- Las suites compartidas `Appender`, `Copier` y `Copier` con directorio virtual.
- Copia con espacios, `+` y `%` en la clave, rutas absolutas, origen ausente y rechazo sin solicitud de un origen con `?`.
- `CreateAppend` sobre un objeto normal, escrituras vacías, un lector corto y una posición obsoleta, en ambos casos sin mover el desplazamiento. También el tipo de contenido de la primera adición, el rechazo sin solicitud de tamaños inválidos y `CommitAppend` sin datos.
- El prefijo de un listado de directorio con ruta vacía, en la raíz y con directorio de trabajo.

Tres mutaciones confirmaron que las pruebas fallan si se quita el borrado de `CreateAppend`, el objeto vacío de `CommitAppend` o la corrección del prefijo.

Antes de esta etapa se cancelaron las ocho cargas multipart antiguas que quedaban en el bucket de MinIO de F4.5. Con `--prefix`, MinIO no las listó. Sin el parámetro sí las listó todas, aunque el adaptador siempre envía `prefix`, incluso vacío. El bucket quedó sin cargas pendientes.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(cd services/cos && go generate -mod=readonly ./... && gofmt -w generated.go && go vet -mod=readonly ./...)
(cd services/cos && go test -mod=readonly -race -count=3 ./...)
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

Pendiente con una cuenta real de COS, según la [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access): las suites de `tests/`, la creación con la primera adición, la posición obsoleta, el reemplazo de un objeto normal y la copia de un objeto adjuntable.

### 2026-12-19 · F4.8 · Dropbox y Google Drive

Los siete contenedores del proyecto `gostorage-lab` estaban detenidos. El archivo `$HOME/Desarrollo/go-storage_lab/compose.yaml` no incluye emuladores de Dropbox ni de Google Drive. El servicio `gcs` implementa la API de Cloud Storage. Se dejó el laboratorio intacto y se usaron servidores HTTP locales de `httptest` con los SDK que fija cada módulo. Las pruebas requieren permiso para abrir puertos de escucha en la interfaz local.

Antes del cambio, ninguno de los dos paquetes tenía pruebas ejecutables sin activar la integración. Las tres pruebas de Dropbox y las dos de Drive se omitían. Con Go 1.27.5, después del cambio, se obtuvieron los siguientes resultados en cada una de tres repeticiones con el detector de carreras.

| Módulo                                         | Pruebas locales aprobadas | Pruebas de integración omitidas |
| ----------------------------------------------- | ------------------------: | -------------------------------: |
| [Dropbox](services/dropbox/transfer_test.go)     |                         4 |                                5 |
| [Google Drive](services/gdrive/transfer_test.go) |                         5 |                                3 |

En ambos módulos se ejecutaron las suites compartidas `TestCopier`, `TestCopierWithDir`, `TestMover` y `TestMoverWithDir`. Comprueban el contenido del destino nuevo y del reemplazado, la desaparición del origen al mover y el rechazo de un directorio como destino. Las pruebas específicas cubren el origen ausente, los alias del mismo archivo, las rutas absolutas y relativas, la cancelación y los errores durante el reemplazo.

- En Dropbox se comprobó que la solicitud lleva la autorización, que no se habilita el cambio automático de nombre y que la eliminación del respaldo incluye su revisión. Se simuló una cancelación justo al enviar la copia, después de apartar el destino. El archivo anterior volvió a su ruta y no quedaron respaldos temporales.
- En Drive se probaron un cambio de carpeta, un cambio de nombre en la misma carpeta, un apóstrofo en la ruta, dos coincidencias repartidas entre páginas, la invalidación de la caché y un listado con la primera página vacía. Al simular el rechazo del envío a la papelera después de copiar, la operación informó del fallo y la consulta posterior rechazó la ruta ambigua.

En la raíz pasaron 218 pruebas y subpruebas. Se omitieron las cinco sondas de almacenamiento que requieren servidor o acceso externo (`azfile`, `ftp`, `hdfs`, `ipfs` y `storj`). La regeneración de los dos adaptadores produjo archivos idénticos. La matriz cambió en tres filas y se reprodujo sin diferencias. `go vet` terminó sin errores en ambos módulos.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
docker compose -p gostorage-lab -f "$HOME/Desarrollo/go-storage_lab/compose.yaml" ps --all
for servicio in dropbox gdrive; do
  (
    cd "services/$servicio" || exit 1
    go generate -mod=readonly ./... && gofmt -w generated.go &&
      go vet -mod=readonly ./... &&
      go test -mod=readonly -race -count=3 -v ./...
  ) || exit 1
done
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

**Pendiente con cuentas reales.** Las pruebas de integración siguen condicionadas a `STORAGE_DROPBOX_INTEGRATION_TEST=on` y `STORAGE_GDRIVE_INTEGRATION_TEST=on` con las credenciales correspondientes. La [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) detalla las comprobaciones de permisos, revisiones y recuperación que requieren acceso al proveedor.

### 2026-12-19 · F4.9 · BOS, Kodo y USS

El archivo `/home/rodolfo/Desarrollo/go-storage_lab/compose.yaml` no incluye estos servicios. Se usaron los SDK de los tres módulos con credenciales ficticias, servidores HTTP de prueba en la interfaz local para BOS y Kodo y un transporte en memoria para USS. No se instalaron herramientas ni se usaron cuentas reales. Las dependencias de Go ya estaban en la caché.

Antes del cambio, las operaciones de F4.9 devolvían `ErrNotImplemented`. En BOS se omitió la única prueba de integración. En Kodo pasaron tres pruebas locales y se omitieron dos integraciones. En USS pasaron seis pruebas locales y aún no había una suite de integración.

**Resultados por ejecución.** Se hicieron tres rondas con `-race` y los mismos resultados en cada una. Las columnas cuentan pruebas de Go. Las comprobaciones internas de GoConvey se agrupan bajo la prueba que las ejecuta.

| Módulo                               | Pasaron | Omitidas por falta de cuenta | Cobertura local                                                                                                                                    |
| ------------------------------------- | ------: | ---------------------------: | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| [BOS](services/bos/transfer_test.go)   |       6 |                            4 | Multipart, paginación, selección de partes, cargas concurrentes y Append con desplazamiento obsoleto.                                            |
| [Kodo](services/kodo/transfer_test.go) |       6 |                            4 | Multipart v2, longitud, MD5, paginación, reanudación por ID y tipo de contenido.                                                                 |
| [USS](services/uss/transfer_test.go)   |       9 |                            2 | Multipart, sesiones independientes, reanudación desde otra instancia, sustitución de partes, cancelación y limpieza tras el error `42900007`. |

Las tres suites ejecutan [TestMultiparter](tests/multiparter.go) y [TestMultipartRoundTrip](tests/multipart_roundtrip.go). La segunda carga 8 MiB y tres bytes en dos partes, recupera la sesión y comprueba el contenido publicado después de cancelar una segunda carga sobre la misma clave. BOS también ejecuta [TestAppender](tests/appender.go).

En BOS, `TestConcurrentParts` detectó escrituras simultáneas en `http.Client.Timeout` en `http.Execute` del SDK. Tras serializar las solicitudes del adaptador, pasaron 25 repeticiones con cuatro partes concurrentes. En Kodo, el servidor local recibió al principio una longitud desconocida. Ahora exige que `Content-Length` coincida con los bytes recibidos y que la segunda página use `part-number-marker`.

En la raíz pasaron 220 pruebas y subpruebas. Se omitieron las cinco sondas de almacenamiento de `azfile`, `ftp`, `hdfs`, `ipfs` y `storj`. Se verificaron [los archivos temporales y el orden de las partes](pkg/multipart/parts_test.go). Los tres adaptadores se regeneraron sin diferencias y `go vet` terminó correctamente. La matriz se reprodujo con 15 filas actualizadas.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
for servicio in bos kodo uss; do
  (
    cd "services/$servicio" || exit 1
    go generate -mod=readonly ./... && gofmt -w generated.go &&
      go vet -mod=readonly ./... &&
      go test -mod=readonly -race -count=3 -v ./...
  ) || exit 1
done
(cd services/bos && go test -mod=readonly -race -count=25 -run '^TestConcurrentParts$' .)
go vet -mod=readonly ./pkg/multipart ./tests
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-f49.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-f49.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

**Pendiente con cuentas reales.** La simulación comprueba las solicitudes y la interpretación de las respuestas. Faltan la autenticación, los límites y la persistencia en los servicios reales. Quienes ya tengan acceso autorizado pueden usar un espacio privado desechable y configurar las variables del módulo en su entorno local. Las pruebas escriben y eliminan datos y pueden generar cargos.

| Módulo                                  | Variables de configuración                                                   | Activación                          |
| ---------------------------------------- | ----------------------------------------------------------------------------- | ------------------------------------ |
| [BOS](services/bos/tests/utils_test.go)   | `STORAGE_BOS_NAME`, `STORAGE_BOS_CREDENTIAL`, `STORAGE_BOS_ENDPOINT`    | `STORAGE_BOS_INTEGRATION_TEST=on`  |
| [Kodo](services/kodo/tests/utils_test.go) | `STORAGE_KODO_NAME`, `STORAGE_KODO_CREDENTIAL`, `STORAGE_KODO_ENDPOINT` | `STORAGE_KODO_INTEGRATION_TEST=on` |
| [USS](services/uss/tests/storage_test.go) | `STORAGE_USS_NAME`, `STORAGE_USS_CREDENTIAL`                              | `STORAGE_USS_INTEGRATION_TEST=on`  |

Desde el módulo elegido, ejecutar `go test -mod=readonly -race -count=1 -v -run '^(TestMultiparter|TestMultipartRoundTrip|TestAppender)$' ./tests`. Revisar las cargas incompletas y los directorios temporales al terminar. La [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) recoge los casos adicionales y cómo comunicar resultados sin exponer secretos.

### 2026-12-19 · F4.10 · Azure Files y Storj

Antes de F4.10, ambos módulos compilaban sin ejecutar pruebas locales. Se omitieron dos integraciones de Azure Files y una de Storj. La primera prueba de regresión de Azure Files falló en `NewServicer` con `not implemented`. La matriz registraba ese mismo resultado en ambos servicios.

**Pruebas sin red de Storj ni cuentas externas.** Se ejecutaron tres rondas con `-race`. La tabla indica los resultados de cada ronda. Los dos adaptadores ejecutan [TestServicer](tests/servicer.go), que crea un recurso de nombre único, lo consulta, lo busca en el listado, lo elimina y comprueba que dejó de existir.

| Módulo                                       | Pasaron | Integraciones omitidas | Qué se verificó                                                                                                                                                                                                                                                                                  |
| --------------------------------------------- | ------: | ---------------------: | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Azure Files](services/azfile/service_test.go) |       5 |                      4 | El SDK v0.8.0 firmó las solicitudes contra un servidor HTTP local. Se probaron dos páginas de recursos compartidos, permisos, directorios existentes y la suite `TestAppender`.                                                                                                                |
| [Storj](services/storj/service_test.go)        |       4 |                      4 | Uplink v1.13.0 abrió y cerró un proyecto con un permiso sintético. Se comprobó el rechazo de entradas inválidas antes de abrir una carga. Se simularon los buckets, la denegación de acceso, el error al eliminar un bucket no vacío y un fallo después de la primera entrada del listado. |

En Azure Files se comprobó que una lectura corta de la fuente no amplía el archivo, que un identificador de versión obsoleto impide escribir y que el desplazamiento se conserva tras un fallo de rango. La prueba de recuperación simula además la sustitución del archivo antes de intentar restaurarlo y comprueba que la versión nueva se conserva. [Azurite](https://learn.microsoft.com/en-us/azure/storage/common/storage-use-azurite) no cubre Azure Files.

La regeneración de ambos módulos reprodujo los archivos sin diferencias. `go vet` pasó en ambos y en los paquetes de pruebas y auditoría de la raíz. La matriz se reprodujo sin diferencias. En la raíz pasaron 220 pruebas y subpruebas. Las únicas tres omisiones fueron las aperturas de almacenamiento de FTP, HDFS e IPFS.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
for servicio in azfile storj; do
  (
    cd "services/$servicio" || exit 1
    go generate -mod=readonly ./... && gofmt -w generated.go &&
      go vet -mod=readonly ./... &&
      go test -mod=readonly -race -count=3 -v ./...
  ) || exit 1
done
go vet -mod=readonly ./tests ./internal/cmd/audit
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

**Integraciones voluntarias.** Ejecutar `go test -mod=readonly -race -count=1 -v ./tests` desde el módulo elegido con las variables correspondientes. Las pruebas administrativas requieren activación independiente y crean y eliminan recursos temporales. Usar una cuenta o un proyecto desechable. Revisar los costes y limpiar los recursos sobrantes. Los [casos específicos de cada proveedor](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) incluyen las diferencias que se quieren comprobar en el servicio alojado.

| Módulo                                             | Configuración                                                                                                                                                        | Activación                                                                                                                                                               |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Azure Files](services/azfile/tests/storage_test.go) | `STORAGE_AZFILE_ENDPOINT` y `STORAGE_AZFILE_CREDENTIAL` en formato `hmac:cuenta:clave`. Para archivos, indicar un recurso existente en `STORAGE_AZFILE_NAME`. | `STORAGE_AZFILE_SERVICE_TEST=on` para `TestServicer`. `STORAGE_AZFILE_INTEGRATION_TEST=on` para `TestStorage`, `TestDir` y `TestAppender`.                    |
| [Storj](services/storj/tests/storage_test.go)        | `STORAGE_STORJ_CREDENTIAL` en formato `apikey:<permiso serializado>`. Para objetos, indicar un bucket existente en `STORAGE_STORJ_NAME`.                        | `STORAGE_STORJ_SERVICE_TEST=on` para `TestServicer` y `TestNonEmptyBucket`. `STORAGE_STORJ_INTEGRATION_TEST=on` para `TestStorager` y `TestInterruptedWrite`. |

**Red local de Storj.** El registro de imágenes de [Storj Up](#69-red-local-de-storj-con-docker-compose) seguía sin resolver. Se ejecutaron tres rondas con [TestPlanet y PostgreSQL 18](#alternativa-local-con-testplanet-y-postgresql) por TCP. En cada ronda pasaron 29 pruebas y subpruebas del adaptador, incluidas `TestServicer`, `TestNonEmptyBucket`, `TestStorager` y `TestInterruptedWrite`. Solo se omitió `TestListEmptyDir` porque el adaptador carece de `CreateDir`. Quedan pendientes QUIC y la validación en un satélite alojado.

Al cerrar el proyecto con `-race`, Uplink detectó cargas abiertas cuando el lector era nulo con tamaño positivo o terminaba antes de lo declarado. Tras corregir [Write](services/storj/storage.go), la [prueba de interrupción](services/storj/tests/storage_test.go) entregó 64 KiB, declaró un byte más y comprobó que se devolvía `io.ErrUnexpectedEOF`, se conservaba el objeto anterior y el proyecto cerraba sin cargas pendientes. También se verificó que eliminar un bucket con contenido falla y deja el objeto intacto.

### 2026-12-19 · F5.1 · OCI Object Storage

La [prueba de configuración](services/ocios/config_test.go) reprodujo el rechazo de la cadena documentada y el error `not implemented` del constructor. El módulo ahora construye el cliente sin contactar con Oracle. No requiere la CLI, el SDK de OCI ni un contenedor. Las dependencias de las pruebas compartidas ya estaban en caché.

El [servidor HTTPS de prueba](services/ocios/api_test.go) abre un puerto local efímero. Cada prueba genera una clave RSA y un perfil en un directorio temporal. El servidor verifica la firma sobre el método, la ruta y la consulta recibidos, las cabeceras firmadas y el resumen SHA-256 del cuerpo JSON. Simula la consulta del espacio de nombres, los buckets, los objetos y las cargas multipart.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(
  cd services/ocios || exit 1
  export STORAGE_OCIOS_INTEGRATION_TEST=off STORAGE_OCIOS_SERVICE_TEST=off
  go generate -mod=readonly ./... && gofmt -w generated.go &&
    go vet -mod=readonly ./... && go build -mod=readonly ./... &&
    go test -mod=readonly -race -count=3 -json ./...
)
go vet -mod=readonly ./internal/cmd/audit
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

En cada una de las tres rondas pasaron 36 pruebas y subpruebas locales. Se omitieron `TestListEmptyDir` porque el adaptador no implementa `CreateDir` y las cuatro integraciones alojadas porque estaban desactivadas. Se verificó la paginación de buckets, objetos y partes, la lectura por rangos con caracteres especiales, la eliminación del marcador de un directorio sin borrar sus hijos y la recuperación de una carga tras rechazar un ETag incorrecto. Una prueba detectó que la primera implementación ocultaba un error de autorización ambiguo al eliminar. Tras la corrección devuelve `ErrPermissionDenied`.

La regeneración del adaptador reprodujo `generated.go`. La matriz se regeneró dos veces con idéntico resultado. En la raíz pasaron 220 pruebas y subpruebas. Se omitieron las sondas de apertura de FTP, HDFS e IPFS.

**Integración voluntaria.** Las [pruebas alojadas](services/ocios/tests/storage_test.go) requieren acceso autorizado y recursos desechables. La [ficha de OCI](docs/README/services/ocios.md#integration-tests) describe la configuración. `STORAGE_OCIOS_INTEGRATION_TEST=on` activa las tres pruebas de objetos en un bucket existente. `STORAGE_OCIOS_SERVICE_TEST=on` activa por separado la creación y eliminación de un bucket en el compartimento elegido. Comprobar costes, versiones y cargas pendientes. Quedan por validar la aceptación de las firmas, las políticas IAM y el comportamiento del servicio real.

### 2026-12-20 · F5.2 · ZIP

Se usó Go 1.27.5 en Linux sobre `9d58e2e` con los cambios locales de ZIP. Las [pruebas del módulo](services/zip/storage_test.go) crean archivos temporales con `archive/zip`. No requieren un servidor ni credenciales.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(
  cd services/zip || exit 1
  go generate -mod=readonly ./... && gofmt -w generated.go &&
    go vet -mod=readonly ./... && go build -mod=readonly ./... &&
    GODEBUG=zipinsecurepath=0 go test -mod=readonly -race -count=3 -cover -json ./...
)
(cd services/tar && go test -mod=readonly -race -count=1 -json ./...)
go vet -mod=readonly ./internal/cmd/audit
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

Pasaron las 12 pruebas de ZIP en cada una de las tres rondas, tanto con la configuración predeterminada como con la validación estricta de rutas. Pasaron también las siete pruebas de TAR. En la raíz pasaron 221 pruebas y subpruebas. Las únicas omisiones fueron las sondas de apertura de FTP, HDFS e IPFS, que requieren servidor. La regeneración reprodujo `generated.go` y la [matriz](docs/README/API-MATRIX.csv) se obtuvo de nuevo sin diferencias. Los ejemplos de la [guía de ZIP](docs/README/services/zip.md) compilaron desde un módulo temporal con los dos reemplazos locales.

Las pruebas cubren archivos sin compresión y Deflate, prefijos, directorios inferidos, 520 entradas repartidas en varias páginas, rangos, errores del escritor, CRC incorrecto, cancelación, lecturas concurrentes y cierre. Antes de la corrección, `TestInvalidMember` aceptaba un enlace simbólico llamado `docs/link/` y la entrada `docs/C:/file` bajo el prefijo `docs/`. Ahora ambas aperturas devuelven errores controlados.

**Interoperabilidad local.** Se compararon los listados y los bytes del [ejemplo](services/zip/examples/basic/main.go) con `unzip -Z1`, `unzip -p` y el archivo original. Se usaron Info-ZIP Zip 3.0, UnZip 6.00 y Python 3.14.11. Se verificaron por separado dos casos de ZIP64 creados con `zipfile` de Python.

- Un miembro Deflate contenía 4 GiB de ceros seguidos de los 16 bytes de `ZIP64-0123456789`. `Stat` informó 4 294 967 312 bytes. Con `WithOffset(1 << 32)` y `WithSize(16)`, la salida coincidió con los últimos 16 bytes de `unzip -p`. La lectura procesó el prefijo sin materializar el archivo descomprimido en disco.
- En un archivo disperso se situó la cabecera local de un miembro sin compresión en el desplazamiento 4 294 968 320. El ejemplo lo enumeró y devolvió los mismos bytes que Python y UnZip.

Un archivo BZIP2 se pudo listar y su lectura devolvió un error de algoritmo no admitido. La [solicitud a colaboradores](docs/README/CONTRIBUTING.md#local-zip-checks) queda acotada a archivos creados por otras herramientas.

### 2026-12-20 · Sondas de FTP, HDFS e IPFS

Se comprobó con Docker Compose que los siete servicios de `gostorage-lab` estaban activos. En la revisión `9d58e2e` con los cambios locales de F5.2, la sonda omitía las tres aperturas independientemente del estado del servidor. Tras la corrección, [TestConstructors](internal/cmd/audit/probe_test.go) usa las mismas variables que las suites de cada módulo. Desde la raíz, con los contenedores de las secciones 6.4 a 6.6 en ejecución, se puede repetir la comprobación en una subshell para limitar el alcance de esas variables.

```bash
(
  export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
  unset HADOOP_CONF_DIR HADOOP_HOME
  export STORAGE_FTP_INTEGRATION_TEST=on STORAGE_FTP_CREDENTIAL=basic:user:password
  export STORAGE_FTP_ENDPOINT=tcp:127.0.0.1:2121
  export STORAGE_HDFS_INTEGRATION_TEST=on STORAGE_HDFS_ENDPOINT=tcp:127.0.0.1:8020
  export STORAGE_IPFS_INTEGRATION_TEST=on STORAGE_IPFS_ENDPOINT=http:127.0.0.1:5001
  export STORAGE_IPFS_GATEWAY=http:127.0.0.1:8081

  STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./... || exit 1
  for modulo in ftp hdfs ipfs; do
    (cd "services/$modulo" && go test -mod=readonly -count=1 -race -timeout=150s -json ./tests) || exit 1
  done
)
```

| Ejecución                           | Aprobadas | Fallidas | Omitidas |
| ------------------------------------ | --------: | -------: | -------: |
| Módulo raíz con las tres aperturas |       221 |        0 |        0 |
| FTP con vsftpd                       |        29 |        0 |        0 |
| HDFS con Hadoop 3.4.1                |        29 |        0 |        0 |
| IPFS con Kubo 0.43.1                 |        30 |        0 |        0 |

Cuando las integraciones están desactivadas, la sonda registra tres subpruebas omitidas. Al activar solo HDFS e IPFS, se omitió únicamente FTP. Con las tres activadas se verificaron las capacidades dentro de la prueba de cada proveedor. En dos comprobaciones negativas se retiraron por separado `STORAGE_FTP_ENDPOINT` y `STORAGE_IPFS_GATEWAY`. Ambas fallaron indicando la variable ausente. El CSV generado con las variables de integración presentes coincidió byte por byte con la matriz sin conexión.

**Preparación de F5.3.** Se probó rclone 1.70.3 por HTTP en el puerto 8082. Sin credenciales respondió 401. Con las credenciales del laboratorio se creó una colección temporal y se escribió `niño #1.txt`. La lectura de los bytes 2 a 5 devolvió 206 y el contenido esperado. `PROPFIND` devolvió 207, y `COPY` y `MOVE` devolvieron 201. Se comprobó el contenido después del movimiento y la ausencia de la ruta anterior. Los borrados devolvieron 204 y la consulta final de la colección devolvió 404. Esta comprobación ejercitó el servidor directamente. La integración desde Go sigue pendiente.

### 2026-12-20 · F5.3 · WebDAV

Se usó Go 1.27.5 en Linux sobre `1de6de6` y el contenedor existente `rclone/rclone:1.70.3` del proyecto `gostorage-lab`. La prueba de apertura inicial falló con `connection string is invalid` porque la fábrica solo admitía el directorio de trabajo. Tras incorporar el endpoint y la credencial se verificaron la apertura por cadena, por mapa y por pares.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(
  cd services/webdav || exit 1
  export STORAGE_WEBDAV_ENDPOINT=http://127.0.0.1:8082
  export STORAGE_WEBDAV_CREDENTIAL=basic:lab:local-dav
  export STORAGE_WEBDAV_INTEGRATION_TEST=on
  go generate -mod=readonly ./... && gofmt -w generated.go &&
    go vet -mod=readonly ./... && go build -mod=readonly ./... &&
    go test -mod=readonly -race -count=3 -timeout=180s -cover -json ./...
)
go vet -mod=readonly ./internal/cmd/audit
```

En cada una de las tres rondas pasaron 8 [pruebas locales](services/webdav/storage_test.go) y 31 [pruebas y subpruebas contra rclone](services/webdav/tests/storage_test.go), sin fallos ni omisiones. Las pruebas HTTP simularon servidores que ignoran el rango, respuestas parciales, errores de autorización, redirecciones y errores dentro de un estado múltiple. Una regresión detectó que un 404 de propiedad podía hacer que `Delete` devolviera éxito sin haber comprobado la existencia del recurso. Se corrigió la interpretación de `propstat`.

En rclone se ejecutaron las suites comunes de almacenamiento, directorios, copia y movimiento. `TestNestedFiles` comprobó además los nombres con Unicode y caracteres reservados, los rangos al final del archivo, la creación de padres y la conservación del contenido tras una entrada corta y un intento de borrar un directorio no vacío. El [ejemplo](services/webdav/examples/basic/main.go) enumeró y leyó `niño #.txt`. Se comprobó que las colecciones de prueba se habían eliminado.

El adaptador generado y el CSV se reprodujeron sin diferencias en la segunda ejecución. Pasaron las 221 pruebas y subpruebas de la raíz con [FTP, HDFS e IPFS activados](#2026-12-20--sondas-de-ftp-hdfs-e-ipfs). La sonda de WebDAV valida la fábrica sin conectarse. Las transferencias se verificaron por HTTP local. Quedan por contrastar HTTPS y las particularidades de otros servidores en las [pruebas voluntarias](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

### 2026-12-21 · F5.4 · US3

Se usaron Go 1.27.5 en Linux amd64, la revisión `c0722f4` y los cambios de F5.4. La [prueba de la cadena publicada](services/us3/config_test.go) reprodujo `connection string is invalid` antes de modificar el adaptador. Se reutilizaron la caché de Go, el contenedor `gostorage-lab-minio-1` (imagen local `sha256:d05a230ea76858b8c86ab71fcc1b225ceb4344b1144599bbb966eff21edebadb`) y el bucket `gostorage-test` de la [sección 6.1](#61-minio-server-y-aws-cli-para-s3-y-minio).

Con el laboratorio ya creado y la función `almacen_lab` de la sección 5.2, ejecutar desde la raíz del repositorio. Si MinIO ya estaba en marcha, omitir los pasos de arranque y apagado.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
almacen_lab start minio
curl --retry 6 --retry-connrefused -fsSI http://127.0.0.1:9000/minio/health/ready
(
  cd services/us3 || exit 1
  export STORAGE_US3_ENDPOINT=http://127.0.0.1:9000 STORAGE_US3_LOCATION=us-east-1
  export STORAGE_US3_CREDENTIAL=hmac:gostoragelab:local-minio-pruebas
  export STORAGE_US3_NAME=gostorage-test STORAGE_US3_INTEGRATION_TEST=on
  export STORAGE_US3_SERVICE_TEST=off
  go generate -mod=readonly ./... && gofmt -w generated.go &&
    go mod tidy -diff && go vet -mod=readonly ./... && go build -mod=readonly ./... &&
    go test -mod=readonly -race -count=3 -timeout=180s -json ./... &&
    STORAGE_US3_WORK_DIR=/audit-us3-example/ go run -mod=readonly ./examples/basic
)
almacen_lab run --rm --pull never aws --endpoint-url http://minio:9000 s3api list-objects-v2 \
  --bucket gostorage-test --prefix audit- --query 'length(Contents || `[]`)'
almacen_lab run --rm --pull never aws --endpoint-url http://minio:9000 s3api list-multipart-uploads \
  --bucket gostorage-test --prefix audit- --query 'length(Uploads || `[]`)'
almacen_lab stop minio
```

- En las tres rondas con `-race` pasaron 10 pruebas locales por ronda y Go ejecutó una vez el ejemplo de apertura. El [transporte simulado](services/us3/service_test.go) verificó la firma con el [ejemplo publicado por UCloud](https://www.ucloud-global.com/en/docs/api/summary/signature), las cuatro operaciones de servicio y dos páginas de buckets. Las [pruebas de objetos](services/us3/storage_test.go) comprobaron la selección del dominio S3, los marcadores de objetos, sesiones y partes, la falta de avance, el rechazo de rangos ignorados y los errores de permisos.
- Pasaron 29 [pruebas y subpruebas de integración](services/us3/tests/storage_test.go) por ronda sobre MinIO. `TestMultipartRoundTrip` comparó los bytes publicados después de reanudar, confirmar las partes en orden inverso y cancelar una segunda carga. `TestFailedCommit` comprobó que se puede reintentar tras enviar un ETag incorrecto y que una escritura incompleta conserva el contenido anterior. El ejemplo de listado terminó sin errores. AWS CLI encontró cero objetos y cero cargas pendientes bajo `audit-`. MinIO volvió a quedar detenido.
- Hubo dos omisiones por ronda. `TestListEmptyDir` requiere `CreateDir`, que está deshabilitado. `TestBucketLookup` requiere la API de administración de UCloud. La [prueba opcional](docs/README/services/us3.md#integration-tests) consulta un bucket existente. El [código 15014](https://docs.ucloud.cn/api/ufile-api/error_code) impide borrar un bucket durante sus primeros 20 minutos, por lo que la creación y la eliminación se comprobaron solo en la simulación.
- La regeneración de `generated.go` y de la matriz produjo archivos idénticos en la segunda ejecución. La auditoría raíz con `STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...` registró 221 pruebas y subpruebas satisfactorias. Se omitieron las tres sondas de almacenamiento de FTP, HDFS e IPFS porque sus integraciones estaban desactivadas. No se utilizaron cuentas externas.

### 2026-12-21 · Storj con TestPlanet y Storj Up

En la revisión `de6d77d` se ejecutó el [ensayo de TestPlanet](#alternativa-local-con-testplanet-y-postgresql) con Go 1.27.5, Storj v1.143.2 y PostgreSQL 18.7. Se antepuso `/usr/lib/postgresql/18/bin` a las herramientas de PostgreSQL 19 en `PATH` para ejecutar la versión 18. La prueba usó TCP, un satélite y cuatro nodos locales con las descargas de Go desactivadas.

**TestPlanet funcionó.** Pasaron 29 pruebas y subpruebas del [adaptador de Storj](services/storj/tests/storage_test.go) con el detector de carreras. Se ejecutaron `TestStorager`, `TestServicer`, `TestNonEmptyBucket` y `TestInterruptedWrite`. Solo se omitió `TestListEmptyDir` porque el adaptador carece de `CreateDir`. Después del resultado satisfactorio del adaptador, los nodos registraron mensajes de cancelación al cerrar la red. `TestLocalPlanet/Postgres` terminó correctamente y se comprobó que su proceso temporal de PostgreSQL se había detenido. Quedan pendientes QUIC y un satélite alojado.

**Storj Up siguió bloqueado.** El proyecto existente de la [sección 6.9](#69-red-local-de-storj-con-docker-compose) pasó `docker compose -p gostorage-storj config --quiet` y declaró 18 servicios. El registro `img.dev.storj.io` devolvió `NXDOMAIN`. Faltaban las tres imágenes de ese registro, el proyecto tenía cero contenedores y el puerto 7777 estaba sin escucha. No se intentó arrancar la red ni obtener credenciales.

### 2026-12-21 · F5.5 · CephFS

Sobre `de6d77d`, con Go 1.27.5 en Debian amd64 y el [laboratorio de la sección 6.8](#68-cephfs-mediante-microceph-en-una-máquina-virtual), `TestMountedDirectory` reprodujo el error `cephfs new_storager: []: not implemented` antes de implementar el adaptador. Se reutilizó el volumen `gostorage` de MicroCeph (Ceph Squid 19.2.3, Ubuntu 24.04, un nodo, tres OSD y un MDS activo). El cliente del kernel de Debian ya tenía una sesión con la identidad `client.gostorage`.

Ejecutar desde la raíz del repositorio con la caché de módulos preparada. El bloque verifica el origen y el destino del montaje antes de habilitar la integración. Cada suite que escribe crea y elimina su propio subdirectorio temporal.

```bash
(
  set -eu
  export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
  export STORAGE_CEPHFS_INTEGRATION_TEST=on
  export STORAGE_CEPHFS_WORK_DIR=/mnt/gostorage/tests
  findmnt -rn -M /mnt/gostorage -t ceph -o SOURCE | grep -E '^gostorage@[^.]+\.gostorage=/$'
  test "$(realpath "$STORAGE_CEPHFS_WORK_DIR")" = /mnt/gostorage/tests
  test "$(findmnt -rn -T "$STORAGE_CEPHFS_WORK_DIR" -o TARGET)" = /mnt/gostorage
  test -w "$STORAGE_CEPHFS_WORK_DIR"
  (
    cd services/cephfs
    go run -mod=readonly ./examples/basic
    go test -race -count=1 -mod=readonly -timeout=3m -json ./...
  )
  STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
)
```

- **CephFS**. Pasaron 42 pruebas y subpruebas, sin fallos ni omisiones. Las [ocho pruebas locales](services/cephfs/storage_test.go) cubren la configuración, el rechazo de un directorio local, los límites de acceso, los rangos, los errores de escritura, la cancelación, la reanudación del listado y los desplazamientos de anexado.
- **Montaje real**. Las otras [34 pruebas y subpruebas](services/cephfs/tests/storage_test.go) abrieron el almacenamiento por pares, mapa y cadena de conexión. Se probaron archivos, directorios, copias, movimientos, enlaces y anexado. Una lectura independiente con `os.ReadFile` confirmó que la escritura incompleta conservó el archivo anterior. El listado se reanudó desde la última ruta entregada y el directorio de pruebas quedó vacío. El ejemplo imprimió `/mnt/gostorage/tests/`.
- **Módulo principal**. Pasaron 221 pruebas y subpruebas y no hubo fallos. Se omitieron solo las comprobaciones de almacenamiento de FTP, HDFS e IPFS, cuyas integraciones estaban desactivadas. La sonda de CephFS abrió el montaje y contrastó las capacidades con los metadatos.
- **Reproducibilidad**. Pasaron `go vet`, `go build` y `go mod tidy -diff` en el módulo. También compiló con `CGO_ENABLED=0`. Dos generaciones consecutivas de `generated.go` produjeron el mismo archivo y la segunda generación de la matriz coincidió con la versión guardada.

El ensayo utilizó un solo nodo. Quedan pendientes los límites de cuota y la recuperación ante el relevo del MDS en un clúster con varios nodos.

### 2026-12-22 · F6.1 · Bloques y páginas de Azure Blob

Se reutilizaron Azurite 3.35.0 y el contenedor de blobs `gostorage-test` con la cuenta pública de desarrollo y el endpoint de la [sección 6.2](#62-azurite-para-azure-blob-storage). Cada prueba de integración trabaja bajo un prefijo aleatorio. El contenedor de Docker estaba detenido al inicio y volvió a quedar detenido al terminar. Se usaron Go 1.27.5 en Linux amd64 y el SDK de Azure Blob v0.14.0.

Para repetir la verificación desde la raíz, iniciar Azurite y exportar las cuatro variables `STORAGE_AZBLOB_*` de la sección 6.2 en la misma sesión. Ejecutar la auditoría del núcleo por separado, con las integraciones externas desactivadas.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(
  cd services/azblob || exit 1
  go test -mod=readonly -race -count=1 -timeout=4m -json ./...
)
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

- **Azure Blob.** Pasaron 54 pruebas y subpruebas sin omisiones. Las 14 locales incluyen [validaciones y solicitudes simuladas](services/azblob/block_page_test.go). Se verificaron el rechazo de parámetros inválidos, la cancelación, las cabeceras, la selección de la versión pendiente de un bloque y el rechazo de una lista con un identificador mal codificado. La capacidad de 8 TiB se comprobó en la cabecera de una solicitud simulada.
- **Integración.** Las otras 40 pasaron en Azurite. Las [pruebas de transferencia](services/azblob/tests/transfer_test.go) comprobaron que una publicación fallida conserva el contenido anterior y que repetir un identificador al publicar repite sus bytes. Se combinaron un bloque de 8 MiB más un byte, preparado en disco, y otro vacío. Una actualización de 4 MiB a partir del byte 512 dejó intacta la primera página. También se comprobó que volver a crear el blob sustituye los datos y que una lectura corta de la fuente impide la escritura.
- **Núcleo.** Pasaron 222 pruebas y subpruebas. Solo se omitieron las cuatro sondas de almacenamiento de CephFS, FTP, HDFS e IPFS. Pasaron `go vet` en ambos módulos, `go build` y `go mod tidy -diff` en Azure Blob y la segunda comparación de la [matriz](docs/README/API-MATRIX.csv).

La ejecución se limitó al emulador y las simulaciones locales. En [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) se indican las pruebas que pueden repetir los colaboradores con acceso autorizado a Azure.

#### Segunda ejecución con los cuatro servicios activos

El 22 de diciembre se repitió la auditoría con las cuatro integraciones habilitadas a la vez. El lanzador local reutilizó los siete contenedores de Compose, OSS y el volumen CephFS `gostorage` ya montado en `/mnt/gostorage`. Desde la raíz del repositorio se puede repetir la comprobación con el siguiente comando.

```bash
GOPROXY=off ~/Desarrollo/go-storage_lab/levantar-labs.sh -- bash -ec '
  GOFLAGS=-race go test -mod=readonly -count=1 -timeout=4m -json ./...
  for modulo in cephfs ftp hdfs ipfs; do
    (cd "services/$modulo" && go test -mod=readonly -race -count=1 -timeout=3m -json ./tests)
  done
'
```

Pasaron las 222 pruebas y subpruebas del núcleo y las 122 de integración (34 de CephFS, 29 de FTP, 29 de HDFS y 30 de IPFS), sin fallos ni omisiones. El recuento del núcleo se mantiene en 222 porque [TestConstructors](internal/cmd/audit/probe_test.go) comprueba las capacidades dentro de la prueba de cada proveedor. Solo crea una subprueba adicional de almacenamiento cuando debe registrar una omisión.

### 2026-12-22 · F6.2 · Firmas HTTP de eliminación y multipart

Se reutilizaron MinIO, el nodo IPFS, su gateway y los demás servicios del laboratorio. El lanzador habilitó las sondas de los 27 proveedores, incluidos CephFS, FTP, HDFS e IPFS. Las pruebas de OSS y QingStor se ejecutaron por separado con credenciales ficticias y un receptor HTTP local. El emulador de OSS tiene cobertura parcial y las pruebas de aceptación de firmas en ambos proveedores requieren acceso autorizado.

Desde la raíz del repositorio, con Go 1.27.5 y las dependencias en caché, se puede repetir la ejecución local con los siguientes comandos.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
(
  unset STORAGE_OSS_INTEGRATION_TEST STORAGE_QINGSTOR_INTEGRATION_TEST
  for modulo in oss qingstor; do
    (cd "services/$modulo" && go test -mod=readonly -race -count=1 -timeout=4m -json ./...) || exit 1
  done
)
~/Desarrollo/go-storage_lab/levantar-labs.sh -- bash -ec '
  for modulo in s3 ipfs; do
    (cd "services/$modulo" && go test -mod=readonly -race -count=1 -timeout=4m -json ./...)
  done
  GOFLAGS=-race go test -mod=readonly -count=1 -timeout=4m -json ./...
'
```

| Módulo y alcance | Aprobadas | Omitidas | Fallidas |
|---|---:|---:|---:|
| Núcleo y sondas de constructores | 222 | 0 | 0 |
| S3 con MinIO | 71 | 0 | 0 |
| IPFS con gateway local | 31 | 0 | 0 |
| OSS con SDK local | 4 | 6 | 0 |
| QingStor con SDK local | 63 | 7 | 0 |
| **Total de pruebas y subpruebas** | **391** | **13** | **0** |

- **S3.** [TestHTTPSigner](services/s3/tests/storage_test.go) comprobó la iniciación, la subida de una parte, el ETag del listado, la publicación y la lectura de los bytes. Cancelar dos veces una carga conservó el objeto previo. La eliminación firmada posterior lo retiró. En `TestExpiredSignedDelete`, MinIO respondió con HTTP 403 al enviar después de dos segundos una solicitud con vigencia de un segundo. El objeto seguía presente. Una solicitud nueva sobre la misma clave obtuvo HTTP 204.
- **IPFS.** [TestGatewayURL](services/ipfs/tests/storage_test.go) obtuvo el mismo enlace por CID con plazos de un segundo y una hora. Después de dos segundos el primer enlace devolvió HTTP 200 y el contenido original. También se abrió el almacenamiento con la cadena de conexión local de la [ficha de IPFS](docs/README/services/ipfs.md#connection-string).
- **OSS y QingStor.** [TestSignedRequests](tests/signed_requests.go) comprobó método, ruta, identificador de carga, caducidad Unix, presencia de firma, longitud y cabecera `Content-MD5`. El receptor devolvió el cuerpo enviado. Los adaptadores comprobaron el XML de [OSS](services/oss/signed_multipart_test.go) con numeración desde uno y el JSON de [QingStor](services/qingstor/signed_multipart_test.go) desde cero. Se omitieron las 13 pruebas de integración de estos módulos. El receptor local carece de un verificador de firmas del proveedor.

Pasaron `go build -mod=readonly ./...`, `go vet -mod=readonly ./...` y `go mod tidy -diff` en los cinco módulos. En S3, OSS y QingStor se ejecutaron dos veces `GOFLAGS=-mod=readonly go generate -mod=readonly -run 'internal/cmd' ./...` y `gofmt -w generated.go`. El filtro selecciona el generador del adaptador y deja intacto el doble de prueba de QingStor. Coincidieron las dos generaciones y la segunda comparación de la [matriz](docs/README/API-MATRIX.csv). Las comprobaciones en servicios comerciales figuran en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

### 2026-12-22 · F6.3 · Solicitudes HTTP de lectura

La [prueba de las interfaces documentadas](internal/cmd/audit/probe_test.go) detectó tres menciones de `Reacher` sin operaciones públicas asociadas. Tras actualizar el README y las fichas de S3 y QingStor, pasaron las 223 pruebas y subpruebas del núcleo sin omisiones, incluidas las sondas de los 27 proveedores con los laboratorios activos. También pasaron `go vet` y la segunda comparación de la matriz. Para repetir la verificación del núcleo desde la raíz se usó el lanzador local.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
~/Desarrollo/go-storage_lab/levantar-labs.sh -- bash -ec '
  GOFLAGS=-race go test -mod=readonly -count=1 -timeout=4m -json ./...
'
```

Por separado se extrajo la función [`readRequest`](README.md#http-read-requests) sin modificarla y se compiló en cinco pruebas temporales con el detector de carreras. Pasaron los cinco casos.

- **S3 e IPFS.** Se escribió un objeto de prueba con una clave aleatoria en cada servicio y se envió el GET devuelto por la función. MinIO recibió una solicitud firmada con `X-Amz-Expires=300`. El gateway de IPFS recibió una ruta `/ipfs/<CID>` sin parámetros. Ambos devolvieron HTTP 200 y los bytes originales. Las pruebas eliminaron los objetos al terminar.
- **OSS y QingStor.** Con credenciales ficticias se comprobó que los SDK prepararon un GET con la clave esperada, firma y caducidad de cinco minutos. Al comprobar QingStor se corrigió la expectativa de la prueba temporal, ya que el SDK incluyó el bucket en la ruta. La aceptación por ambos proveedores sigue pendiente.
- **Operación deshabilitada.** Con `types.UnimplementedStorager` la función devolvió una solicitud nula y `types.ErrNotImplemented`.

### 2026-12-22 · F6.4 · Reanudación en OSS, OBS y Azure Blob

Se usaron Go 1.27.5, los contenedores existentes de MinIO y Azurite, y una instancia temporal de OSS Emulator en loopback. La [prueba de 201 objetos](tests/continuation.go) comprueba los modos prefijo y directorio. En la primera ejecución, OBS y Azure Blob llegaron al final del listado sin proporcionar un punto de reanudación. Tras habilitar el marcador en cada adaptador, ambos entregaron en orden todas las claves al reabrir el listado. La misma prueba pasó en S3 contra MinIO.

OSS Emulator devolvió `IsTruncated=true` sin `NextMarker` y el primer intento terminó con `io.ErrNoProgress`. En páginas que contienen únicamente objetos, el adaptador puede usar la última clave entregada como marcador. Con ese cambio la prueba pasó en ambos modos. Un [caso HTTP simulado](services/oss/continuation_test.go) comprueba que una página truncada con archivos y prefijos comunes devuelve un error si falta el marcador del servicio.

| Ejecución con `-race -count=1` | Pruebas y subpruebas aprobadas | Omitidas |
|---|---:|---:|
| Raíz, con `STORAGE_AUDIT_TEST=on` | 223 | 4 |
| Azure Blob, con Azurite | 58 | 0 |
| OBS, con MinIO | 48 | 1 |
| S3, con MinIO | 71 | 0 |
| OSS, sin integración, incluidas las pruebas HTTP locales | 10 | 7 |
| OSS Emulator, selección de operaciones compatibles y reanudación | 26 | 0 |

La raíz omitió las sondas de CephFS, FTP, HDFS e IPFS. OBS omitió la prueba de directorio vacío porque carece de `CreateDir`. En OSS, las siete entradas de integración estaban desactivadas durante la ejecución sin emulador. La última fila corresponde a una ejecución separada con el emulador, un bucket temporal y la integración activada.

Para repetir las integraciones, usar las variables y la preparación de buckets de las secciones de [OSS Emulator](#4-oss-emulator-instalado), [MinIO](#61-minio-server-y-aws-cli-para-s3-y-minio) y [Azurite](#62-azurite-para-azure-blob-storage). Ejecutar la suite desde el módulo correspondiente. La selección de OSS evita operaciones que el emulador instalado no admite.

```bash
# services/azblob, services/obs y services/s3, con su integración activada
go test -mod=readonly -race -count=1 -timeout=5m ./...

# services/oss, con OSS Emulator activo y STORAGE_OSS_INTEGRATION_TEST=on
go test -mod=readonly -race -count=1 ./tests \
  -run '^TestResumeListing$|^TestStorage$/^Test(Delete|List|Metadata|Path|Read|String|Write)$'
```

Las pruebas locales de [OSS](services/oss/continuation_test.go), [OBS](services/obs/multipart_test.go) y [Azure Blob](services/azblob/continuation_test.go) separan dos cargas de la misma clave entre páginas. En OSS se inspeccionó el marcador de una solicitud firmada de listado de partes. Las pruebas de buckets de OSS y contenedores de Azure usaron respuestas simuladas. Se solicitan [comprobaciones con cuentas autorizadas](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

Pasó `go vet -mod=readonly ./...` en los cuatro módulos de servicio. La regeneración de OSS, OBS y Azure Blob con `go generate -mod=readonly -run internal/cmd .` y `gofmt -w generated.go` reprodujo los tres adaptadores. La [matriz](docs/README/API-MATRIX.csv) conservó sus 972 filas de operaciones. Los cambios amplían las opciones de operaciones ya habilitadas.

### 2026-12-22 · F6.4 · Reanudación en GCS, Google Drive, Dropbox y Azure Files

Con Go 1.27.5 se reutilizó el contenedor `gostorage-lab-gcs-1` de fake-gcs-server 1.52.3, configurado en memoria con `-public-host 127.0.0.1:4443` y el bucket existente `gostorage-test`. [TestListPages](services/gcs/tests/transfer_test.go) escribió 201 objetos en un directorio aleatorio, comprobó el orden en ambos modos y eliminó los objetos. El emulador los devuelve en una sola respuesta cuando se omite `maxResults`. Con ese parámetro puede truncar la respuesta sin entregar un token.

Las [pruebas HTTP de GCS](services/gcs/continuation_test.go) detectaron que el código anterior devolvía un marcador vacío y rechazaba la opción de reanudación. Se simuló una página de 203 objetos visibles y un prefijo oculto. El token apareció al entregar el objeto 203. El [listado por prefijo](services/gcs/transfer_test.go) también comprobó una página corta con 150 objetos visibles. Se verificaron la reanudación de buckets, dos cargas distintas de la misma clave, una página de partes descartada por el filtro de resultados intermedios de Compose y el rechazo de un token repetido.

La [prueba compartida](tests/continuation.go) comprueba el estado inicial, el límite de la primera página, la reapertura y el fin del listado. Se ejecutó con los SDK de [Drive](services/gdrive/transfer_test.go), [Dropbox](services/dropbox/transfer_test.go) y [Azure Files](services/azfile/service_test.go) contra servidores HTTP locales. Antes de los cambios, Drive y el listado de recursos compartidos de Azure no entregaban un marcador. Dropbox devolvía la ruta del padre para una subcarpeta y Azure Files omitía la ruta de varias entradas. Las pruebas verifican además el cursor final de Dropbox, una página vacía de Drive y la conservación del directorio y el prefijo en FileREST.

| Ejecución con `-race -count=1` | Pruebas y subpruebas aprobadas | Omitidas |
|---|---:|---:|
| Núcleo y sondas con FTP, HDFS e IPFS activos | 223 | 1 |
| GCS, incluidas 36 pruebas y subpruebas de integración con el emulador | 47 | 0 |
| Google Drive | 6 | 3 |
| Dropbox | 7 | 5 |
| Azure Files | 10 | 4 |

La sonda de CephFS se omitió porque el volumen no estaba montado. Las otras doce omisiones corresponden a integraciones que requieren acceso externo. Las pruebas de paginación usaron respuestas simuladas. Las verificaciones con cuentas autorizadas se describen en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

Para repetir la ejecución, usar las variables de [GCS](#63-fake-gcs-server-para-google-cloud-storage) solo dentro de su módulo y las de las [sondas de FTP, HDFS e IPFS](#2026-12-20--sondas-de-ftp-hdfs-e-ipfs) en la raíz. Mantener desactivadas las integraciones comerciales.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
# Desde services/gcs, services/gdrive, services/dropbox y services/azfile
go generate -mod=readonly ./... && gofmt -w generated.go
go vet -mod=readonly ./...
go test -mod=readonly -race -count=1 -timeout=4m -json ./...

# Desde la raíz
go vet -mod=readonly ./...
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -timeout=4m -json ./...
```

Pasaron `go vet` y la comparación de los cuatro archivos generados tras repetir la generación. La [matriz](docs/README/API-MATRIX.csv) conservó las 972 combinaciones de proveedor y operación. La reanudación amplía las opciones de operaciones que ya estaban habilitadas.

#### Repetición de F6.4 con CephFS

Con la máquina virtual `cephfs` activa y el monitor de MicroCeph accesible, se montó el volumen `gostorage` en `/mnt/gostorage`. Se comprobó el origen del montaje, el tipo `ceph` y la ubicación de `/mnt/gostorage/tests` antes de ejecutar los [comandos de F5.5](#2026-12-21--f55--cephfs). El directorio estaba vacío al comenzar y al terminar.

Pasaron `go vet` y las 42 pruebas y subpruebas del módulo con `-race -count=1`, incluidas 8 locales y 34 de integración. [TestMountedReplacement](services/cephfs/tests/storage_test.go) confirmó que una escritura incompleta conservó el contenido original y que, tras guardar la posición de `a`, el listado se reanudó en `b` y llegó al final.

Se repitió la auditoría del núcleo con las variables de CephFS y las de [FTP, HDFS e IPFS](#2026-12-20--sondas-de-ftp-hdfs-e-ipfs). Pasaron las 223 pruebas y subpruebas sin fallos ni omisiones. La sonda de almacenamiento de CephFS quedó cubierta dentro de `TestConstructors/cephfs`. Las doce integraciones comerciales de la tabla anterior siguen pendientes.

### 2026-12-22 · F6.4 · Integración con Dropbox

Se ejecutaron las [cinco suites de integración](services/dropbox/tests/storage_test.go) y la [prueba de reanudación](services/dropbox/continuation_test.go) con una cuenta autorizada, el SDK v6.0.5 y el detector de carreras. La [preparación de las pruebas](services/dropbox/tests/utils_test.go) añade una barra al final de `WorkDir` porque la prueba de rutas absolutas concatena el nombre directamente. Cada suite elimina su directorio UUID y comprueba su ausencia mediante `Stat`.

- En la primera ejecución de `./tests` pasaron 30 pruebas y subpruebas. Se verificaron la lectura por rangos, las escrituras, los listados, el anexado en dos segmentos con comprobación del contenido, las copias, los movimientos y la sustitución de archivos existentes. `TestDir` falló en dos llamadas a `CreateDir` mientras también se probaba la paginación. El error `unexpected` carecía de detalle. La misma prueba pasó al repetirla por separado con el mismo binario. El resultado no permite atribuir los fallos a un límite de Dropbox.
- `TestResumeListing` utilizó cinco archivos pequeños y solicitó dos entradas en la primera página en lugar de las 200 habituales. En modo directorio se verificaron cinco rutas e identificadores tras dos reanudaciones. En modo recursivo se esperaban inicialmente seis entradas. Dropbox incluyó también la carpeta consultada. Se corrigió la expectativa de la prueba y se verificaron las siete entradas tras tres reanudaciones. Ambos recorridos coincidieron con sus respectivos listados sin interrupciones, sin pérdidas ni duplicados.
- Sumando las ejecuciones, pasaron 34 pruebas y subpruebas distintas contra Dropbox. Por separado pasaron las siete pruebas y subpruebas HTTP simuladas y `go vet`. Tras las pruebas y sus repeticiones, una consulta independiente a `files/get_metadata` devolvió `path/not_found` para cada uno de los nueve directorios temporales.

Para [repetir la integración](services/dropbox/tests/README.md) se recomienda ejecutar los paquetes en serie con `-p 1`. La recuperación del destino anterior tras una transferencia interrumpida sigue cubierta por la [simulación local](services/dropbox/transfer_test.go). Las pruebas reales de sustitución verificaron el contenido final tras operaciones satisfactorias.

### 2026-12-23 · F6.4 · Cierre de la reanudación de listados

Se usaron Go 1.27.5 en Linux amd64, la revisión `7df7f1a` y los cambios de F6.4. Las pruebas se ejecutaron con `-race -count=1` y las descargas de Go desactivadas. Se reutilizó el laboratorio local. No se usaron cuentas comerciales en esta ejecución.

| Módulo | Aprobadas | Omitidas | Alcance |
|---|---:|---:|---|
| Raíz | 225 | 1 | Auditoría de constructores con FTP, HDFS e IPFS. La sonda de almacenamiento de CephFS se omitió porque el volumen no estaba montado. |
| COS | 11 | 6 | SDK contra HTTP local. Prefijo, directorio, marcador repetido, dos cargas de una clave y partes no consecutivas. |
| QingStor | 68 | 8 | Simulación de las interfaces del SDK. Filtro de ubicación, desplazamiento de buckets, subdirectorios, página intermedia vacía y cargas de la misma clave. |
| BOS | 7 | 5 | SDK contra HTTP local. Marcadores de objetos y partes. Rechazo del token en el listado de cargas pendientes. |
| Kodo | 7 | 4 | API de gestión y multipart simuladas. Listados por prefijo y directorio, partes de índices 0 y 7 y rechazo del token para sesiones locales. |
| US3 | 44 | 2 | API de buckets simulada con 21 entradas. Integración de objetos y multipart con MinIO. Se omitieron la consulta real de buckets y el directorio vacío. |
| MinIO | 38 | 1 | Servidor local y simulaciones XML de paginación multipart. Se omitió la prueba de directorio vacío. |
| OCI | 39 | 5 | Receptor HTTPS local con verificación de firmas, claves especiales, buckets, cargas filtradas por prefijo y partes. |
| Storj, ejecución sin red | 5 | 6 | Cliente de buckets simulado. Las seis pruebas de integración se ejecutaron aparte en TestPlanet. |
| USS | 11 | 2 | Transporte HTTP simulado. Entre dos sesiones de la misma clave se descartó una de otra clave. Al reanudar tras la última parte se omitió la página del manifiesto. |
| ZIP | 13 | 0 | Archivos temporales. Se verificaron los dos modos al cruzar el límite de 256 entradas y el error por ruta de reanudación ausente. |

**MinIO y US3.** La [prueba compartida](tests/continuation.go) creó y eliminó 201 claves en prefijos aleatorios de `gostorage-test` en `127.0.0.1:9000`. Antes del cambio, ambos adaptadores terminaban el recorrido sin ofrecer un token. Después se reabrieron los listados por prefijo y directorio y se comprobaron todas las claves en orden. Las respuestas paginadas de cargas y partes se simularon por separado. En MinIO, [TestCancelObjectPage](services/minio/transfer_test.go) reprodujo la pérdida de cancelación al pasar del canal del SDK a `Core.ListObjectsV2`. Tras asociar el contexto al transporte de la consulta, pasó tres veces seguidas y también dentro de la suite.

**Storj.** Con el [procedimiento de TestPlanet](#alternativa-local-con-testplanet-y-postgresql) y PostgreSQL 18 pasaron otras 31 pruebas y subpruebas del adaptador. Solo se omitió `TestListEmptyDir`. [TestResumeDirectory y TestResumeBuckets](services/storj/tests/storage_test.go) compararon la reanudación con la iteración continua por TCP. Se usaron dos archivos y un subdirectorio. El orden lo determina Uplink. La red temporal se cerró al terminar `TestLocalPlanet/Postgres`. Quedan pendientes QUIC y un satélite alojado.

Para repetir las pruebas, activar únicamente las variables de [MinIO](#61-minio-server-y-aws-cli-para-s3-y-minio) y [US3](#2026-12-21--f54--us3) en sus respectivos módulos. Mantener `STORAGE_US3_SERVICE_TEST=off`. Usar las [variables de FTP, HDFS e IPFS](#2026-12-20--sondas-de-ftp-hdfs-e-ipfs) solo en la raíz. Ejecutar TestPlanet por separado.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
# Desde cada uno de los diez módulos de proveedor
go generate -mod=readonly ./... && gofmt -w generated.go
go vet -mod=readonly ./...
go test -mod=readonly -race -count=1 -json ./...

# Desde la raíz
go vet -mod=readonly ./...
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -timeout=4m -json ./...
matriz=$(mktemp) &&
  go run -mod=readonly ./internal/cmd/audit > "$matriz" &&
  cmp docs/README/API-MATRIX.csv "$matriz"
```

No hubo fallos en las ejecuciones finales. Pasaron `go vet` y la segunda generación de los diez adaptadores. Se comprobaron también los dobles de prueba generados de QingStor. La matriz conservó sus 972 filas de datos. Las solicitudes de [verificación en los servicios reales](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) distinguen los casos simulados de los probados en el laboratorio.

### 2026-12-23 · F6.5 · Confirmación de los anexados

Se usaron Go 1.27.5 en Linux amd64, la revisión `6560c0e` con los cambios de F6.5 y los contenedores del laboratorio que ya estaban activos. No hizo falta instalar software ni usar cuentas comerciales.

Antes de la corrección, [TestImmediateAppender](tests/appender.go) falló en FS y Memory con `append offset 0 (set: true), want 6`. La lectura previa a la confirmación ya devolvía los datos.

| Módulo, con `-race -count=1` | Pruebas y subpruebas aprobadas | Omitidas | Alcance |
|---|---:|---:|---|
| Raíz, con `STORAGE_AUDIT_TEST=on` | 225 | 1 | Sondas de FTP, HDFS e IPFS activas. CephFS sin montar. |
| FS | 162 | 0 | Directorios temporales. Tres rondas. |
| Memory | 53 | 0 | Sin dependencias externas. |
| Azure Blob | 61 | 0 | Azurite 3.35.0. |
| OSS | 13 | 8 | SDK contra el [receptor HTTP](tests/append_handler.go). Integración desactivada. |
| QingStor | 71 | 9 | SDK contra el mismo receptor y simulaciones existentes. Integración desactivada. |

El receptor publica cada anexado al recibirlo y rechaza con HTTP 409 una posición distinta del tamaño actual. También se repitieron sin fallos las pruebas locales de BOS, COS y Azure Files, que comparten la suite general.

**OSS Emulator.** Se ejecutó una instancia temporal en `127.0.0.1:18080` detrás de un proxy que eliminaba el parámetro `objectMeta` de las solicitudes `HEAD`. El objeto vacío y el primer anexado se pudieron leer antes de confirmar. La comprobación del desplazamiento falló porque el emulador devuelve una posición incorrecta. En `lib/emulator/object.rb` suma uno al tamaño registrado, aunque la [API de OSS](https://www.alibabacloud.com/help/en/oss/developer-reference/appendobject) define la posición siguiente como el tamaño actual. Tras restar uno en el proxy, el valor obtenido después de escribir seis bytes fue cero. Por ello, el emulador no sirve para validar anexados consecutivos.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
# services/memory, services/oss y services/qingstor
go test -mod=readonly -race -count=1 ./...
# services/fs
STORAGE_FS_INTEGRATION_TEST=on go test -mod=readonly -race -count=1 ./...
# services/azblob, con las variables de la sección 6.2
go test -mod=readonly -race -count=1 -timeout=5m ./...
```

Pasó `go vet` en la raíz y en los cinco módulos. La matriz conservó sus 972 filas de datos.

### 2026-12-23 · F6.6 · Interceptores

Se usaron Go 1.27.5, la revisión `280bacd` con los cambios de F6.6 y los contenedores ya activos de FTP, HDFS e IPFS. No hizo falta instalar software.

Las [dos pruebas de `ChainInterceptor`](types/interceptor_test.go) fallaron con el código anterior. Una mostró cierres intercambiados entre dos llamadas solapadas y la otra produjo `WARNING: DATA RACE`. Tras la corrección, el paquete `types` pasó 20 rondas con `-race`. La raíz registró 227 pruebas y subpruebas aprobadas y una omitida, la sonda de CephFS, porque el volumen no estaba montado. Los módulos de los servicios no se repitieron porque ninguno usa interceptores.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
go test -mod=readonly -race -count=20 ./types
# Raíz, con las variables de las sondas de FTP, HDFS e IPFS
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -timeout=4m -json ./...
```

Pasó `go vet` en la raíz y la matriz conservó sus 972 filas de datos.

### 2026-12-23 · F7.1 · Tablas de capacidades

Se usaron Go 1.27.5, la revisión `3837890` con los cambios de F7.1 y los contenedores ya activos de FTP, HDFS e IPFS. No hizo falta instalar software.

[TestPublishedCapabilities](internal/cmd/audit/probe_test.go) falló con las fichas y la matriz anteriores y pasó después de regenerarlas. También falló al desactivar temporalmente `Move` en los metadatos de HDFS. Una segunda generación de la ficha de S3 produjo el mismo archivo. La raíz registró 229 pruebas y subpruebas aprobadas y una omitida, la sonda de CephFS, porque el volumen no estaba montado. Los módulos de los servicios no se repitieron porque su código no cambió.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
go run -mod=readonly ./internal/cmd/audit -docs
go test -mod=readonly -race -count=1 ./internal/cmd/audit
# Raíz, con las variables de las sondas de FTP, HDFS e IPFS
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

Pasó `go vet` en la raíz. La matriz conservó sus 972 filas de datos y solo cambió la columna `docs`.

Una comprobación aparte de las interfaces obsoletas mostró que `*s3.Storage` y `*azblob.Storage` no satisfacen `types.Multiparter`, a diferencia de los tipos de OSS y QingStor. El ejemplo del README queda pendiente para F7.2.

### 2026-12-23 · F7.2 · Ejemplos de la documentación

Se usaron Go 1.27.5, la revisión `7bb842c` con los cambios de F7.2 y los contenedores ya activos de FTP, HDFS e IPFS. No hizo falta instalar software.

[TestDocumentedExamples](internal/cmd/audit/examples_test.go) falló con la documentación anterior y pasó tras corregirla. En una copia del repositorio se introdujeron seis errores: una función inexistente, un argumento de menos, una variable sin usar en un programa completo, una opción desconocida y una credencial y un endpoint no admitidos. La prueba detectó los seis. El programa `examples/multi-backend` se ejecutó con Memory y FS sin errores.

La raíz registró 258 pruebas y subpruebas aprobadas, sin fallos ni omisiones. Esta vez el volumen de CephFS estaba montado y su sonda se ejecutó con `STORAGE_CEPHFS_WORK_DIR=/mnt/gostorage/tests`.

**Ejemplos contra el laboratorio.** Se ejecutaron los programas de los README de S3, MinIO, Azure Blob, GCS, FTP, IPFS y HDFS, cambiando solo la cadena de conexión. OBS, US3, WebDAV y CephFS no tienen un programa así. En los 11 proveedores se ejecutaron además las funciones `upload` y `appendTo` y el bucle de listado del [README](README.md). Se comprobó el contenido leído y se borraron los objetos. Todos pasaron. FTP y WebDAV necesitaron crear antes el directorio de trabajo.

**Suites de integración.** Se ejecutaron en paralelo con `-race` en unos 32 segundos, sin fallos.

| Módulo | Servidor | Pasaron | Omitidas |
|---|---|---:|---:|
| S3 | MinIO | 71 | 0 |
| MinIO | MinIO | 38 | 1 |
| OBS | MinIO | 48 | 1 |
| US3 | MinIO | 44 | 2 |
| Azure Blob | Azurite | 61 | 0 |
| GCS | fake-gcs-server | 47 | 0 |
| FTP | vsftpd | 31 | 0 |
| IPFS | Kubo | 31 | 0 |
| HDFS | Hadoop 3.4.1 | 41 | 0 |
| WebDAV | rclone | 39 | 0 |
| CephFS | MicroCeph en máquina virtual | 42 | 0 |

Se omitió `TestListEmptyDir` en MinIO, OBS y US3 porque esos adaptadores no declaran `CreateDir`, y `TestBucketLookup` en US3 porque requiere la API de UCloud. MinIO no acredita el comportamiento de AWS, Huawei o UCloud, y los emuladores de Azure y GCS tampoco sustituyen a los servicios reales.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
STORAGE_AUDIT_TEST=on go test -mod=readonly -count=1 -run TestDocumentedExamples ./internal/cmd/audit
# Raíz, con las variables de las sondas de FTP, HDFS e IPFS
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -json ./...
```

Pasó `go vet` en la raíz y en `examples`. La matriz conservó sus 972 filas de datos.

### 2026-12-23 · F7.3 · Estado de los servicios

Se usaron Go 1.27.5, la revisión `f4ccbc2` con los cambios de F7.3 y el laboratorio que ya estaba activo. No hizo falta instalar software ni usar cuentas comerciales.

**Pruebas añadidas.** Antes de corregir el código, `TestFetch` de FS falló con una respuesta sin `Content-Length`, y `TestWriteStat` de BOS falló al consultar un objeto eliminado. `TestWriteStat` cubre también Azure Files, Kodo y OSS con servidores HTTP locales. `TestServicer` de MinIO crea, lista y elimina un bucket temporal.

| Módulo, con `-race -count=1` | Servidor | Pasaron | Omitidas |
|---|---|---:|---:|
| S3 | MinIO | 71 | 0 |
| MinIO | MinIO | 39 | 1 |
| OBS | MinIO | 48 | 1 |
| US3 | MinIO | 44 | 2 |
| Azure Blob | Azurite | 61 | 0 |
| GCS | fake-gcs-server | 47 | 0 |
| FTP | vsftpd | 31 | 0 |
| IPFS | Kubo | 31 | 0 |
| HDFS | Hadoop 3.4.1 | 41 | 0 |
| WebDAV | rclone | 39 | 0 |
| CephFS | MicroCeph | 42 | 0 |
| Storj | TestPlanet | 31 | 1 |
| FS | Directorios temporales | 163 | 0 |
| Memory | Sin servidor | 53 | 0 |
| TAR | Archivos temporales | 7 | 0 |
| ZIP | Archivos temporales | 13 | 0 |
| Azure Files | HTTP local | 11 | 4 |
| BOS | HTTP local | 8 | 5 |
| COS | HTTP local | 11 | 6 |
| Dropbox | HTTP local | 7 | 6 |
| Google Drive | HTTP local | 6 | 3 |
| Kodo | HTTP local | 8 | 4 |
| OCI | HTTPS local | 39 | 5 |
| OneDrive | HTTP local | 6 | 1 |
| OSS | HTTP local | 14 | 8 |
| QingStor | HTTP local y simulaciones | 71 | 9 |
| USS | HTTP local | 11 | 2 |
| Raíz | Sondas del laboratorio | 286 | 0 |

No hubo fallos. En MinIO, OBS, US3 y Storj se omitió `TestListEmptyDir` porque no declaran `CreateDir`. En US3 se omitió además `TestBucketLookup`. En los módulos con HTTP local se omitieron las suites que necesitan una cuenta.

En una copia del repositorio se cambió S3 a Stable y se retiraron pruebas de FS, Kodo y MinIO. `TestServiceStatus` detectó los cuatro casos. La [matriz](docs/README/API-MATRIX.csv) permaneció idéntica y pasó `go vet` en la raíz y en los módulos modificados.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
STORAGE_AUDIT_TEST=on go test -mod=readonly -count=1 -run TestServiceStatus ./internal/cmd/audit
# Desde cada módulo, con las variables de su servidor
go test -mod=readonly -race -count=1 -json ./...
```

### 2026-12-23 · F7.4 · Simulación de la publicación

Se empaquetó cada módulo del árbol de trabajo con `golang.org/x/mod/zip` y se sirvió desde un proxy `file://`. Para cada uno se creó un proyecto vacío, sin `replace`, que lo importaba y se compilaba con una caché de módulos separada. No se instaló nada ni se usaron las etiquetas del repositorio.

| Comprobación | Antes | Después |
|---|---|---|
| Servicios que compilan desde un proyecto externo | 0 de 27 | 27 de 27 |
| Núcleo desde un proyecto externo | No aplicable | Correcto |
| `TestReleaseModules` | Falla en OSS y ZIP | Pasa |
| `go mod tidy -diff` | Cambios en ftp, tar, uss y zip | Sin cambios |

La API exportada se comparó con las etiquetas publicadas mediante una copia de `golang.org/x/exp/apidiff`, adaptada para resolver alias. No hubo cambios incompatibles. La comparación inversa del núcleo dio 28, lo que confirma que la herramienta los detecta. En S3 3.0.3 se usaron los `go.mod` y `go.sum` de una revisión posterior, porque esa etiqueta no contiene los módulos a los que apunta.

Los objetivos del [Makefile](Makefile) se probaron en un clon temporal. Crearon las 28 etiquetas previstas y se detuvieron ante una dependencia sin etiquetar, un servicio inexistente y un valor de `BUMP` no válido.

Pasaron `go vet` y las pruebas con `-race` en la raíz, `examples`, `credential`, `endpoint` y los 28 módulos de `services`, sin las variables del laboratorio. Las suites que necesitan un servidor se omitieron, porque esta tarea no cambia el código de los adaptadores. `./internal/cmd/audit` pasó completo con `STORAGE_AUDIT_TEST=on` y la [matriz](docs/README/API-MATRIX.csv) permaneció idéntica.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
go test -mod=readonly -count=1 -run TestReleaseModules ./internal/cmd/audit
```

### 2026-12-23 · F1.3 · Pruebas por módulo en CI

Se ejecutó `testreport` con un proceso por módulo, con `-race` y `GOPROXY=off`, de dos maneras: con servidores recién creados mediante [up.sh](.github/lab/up.sh) en `127.0.0.2` y contra el laboratorio ya iniciado, que incluye CephFS. En ambas pasaron los 32 módulos. La tabla corresponde a la segunda.

| Servicio | Pasaron | Fallaron | Omitidas | Operaciones ejecutadas |
|---|---:|---:|---:|---:|
| azblob | 61 | 0 | 0 | 23 de 26 |
| azfile | 11 | 0 | 4 | 13 de 15 |
| bos | 8 | 0 | 5 | 13 de 18 |
| cephfs | 42 | 0 | 0 | 14 de 14 |
| cos | 11 | 0 | 6 | 13 de 20 |
| dropbox | 7 | 0 | 6 | 8 de 13 |
| fs | 163 | 0 | 0 | 15 de 15 |
| ftp | 31 | 0 | 0 | 8 de 8 |
| gcs | 47 | 0 | 0 | 14 de 17 |
| gdrive | 6 | 0 | 3 | 8 de 10 |
| hdfs | 41 | 0 | 0 | 9 de 9 |
| ipfs | 31 | 0 | 0 | 10 de 11 |
| kodo | 8 | 0 | 4 | 10 de 16 |
| memory | 53 | 0 | 0 | 13 de 13 |
| minio | 39 | 0 | 1 | 16 de 16 |
| obs | 48 | 0 | 1 | 11 de 15 |
| ocios | 39 | 0 | 5 | 15 de 15 |
| onedrive | 6 | 0 | 1 | 6 de 7 |
| oss | 14 | 0 | 8 | 18 de 27 |
| qingstor | 71 | 0 | 9 | 22 de 30 |
| s3 | 71 | 0 | 0 | 24 de 25 |
| storj | 5 | 0 | 6 | 6 de 11 |
| tar | 7 | 0 | 0 | 3 de 3 |
| us3 | 44 | 0 | 2 | 15 de 15 |
| uss | 11 | 0 | 2 | 10 de 12 |
| webdav | 39 | 0 | 0 | 10 de 10 |
| zip | 13 | 0 | 0 | 4 de 4 |

El módulo raíz pasó 289 pruebas sin omisiones. `examples` y `services/example` solo se compilan. Las operaciones de Azure Blob con los servidores nuevos se probaron contra el Azurite del laboratorio anterior, porque su nombre de host siempre apunta a `127.0.0.1`.

En una copia del repositorio, `make build` terminó bien en los 31 módulos que lo ofrecen, y los pasos de `gofmt` y `git diff` no encontraron cambios.

**Windows.** Se compilaron las pruebas unitarias con `GOOS=windows` y se ejecutaron con Wine 12, sin `-race`. Antes fallaban ftp, onedrive, tar y zip, igual que en GitHub, y después pasaron. También fallaron `TestEvalSymlinks` de FS y `TestReadAndLink` de CephFS por el tratamiento de los enlaces simbólicos en Wine. La primera había pasado en GitHub con Windows. La segunda no se ha ejecutado allí.

No se instaló nada. Los contenedores del proyecto `gostorage-ci` quedaron detenidos y el proyecto `gostorage-lab` no se modificó.

### 2026-12-24 · Escritura por rangos en Azure Files

```bash
cd services/azfile
go vet ./... && go test -race -count=1 ./...
```

El servidor HTTP simulado rechaza ahora los rangos de más de 4 MiB y los MD5 incorrectos. Con el código anterior, [TestWriteRanges](services/azfile/service_test.go) falló con 4 MiB + 1 byte, 8 MiB y 8 MiB + 1 byte, y también con una entrada corta. `TestWriteRetry` mostró cuerpos vacíos en los reintentos. Con el cambio pasan todas.

La [prueba de integración](services/azfile/tests/storage_test.go) del mismo nombre escribe y lee archivos de 4 MiB, 4 MiB + 1 byte y 8 MiB + 1 byte, con y sin MD5. Se comprobó con un servidor FileREST simulado que aplica el límite por rango: falla con el adaptador anterior y pasa con el actual.

No requiere instalar nada ni usa el laboratorio. No se ha probado contra Azure.

### 2026-12-24 · Firma V4 de OSS

```bash
(cd services/oss && go vet ./... && go test -race -count=1 ./...)
```

- **Unitarias.** [Las pruebas de firma](services/oss/signature_test.go) fallaron con el código anterior y pasan con el cambio. Comprueban la versión, la región y la caducidad en cabeceras y URL.
- **OSS Emulator.** Con una instancia temporal como la de la [sección 4.2](#42-repetir-la-prueba-con-datos-aislados), en el puerto 18080, pasaron el subconjunto compatible de `TestStorage` y `TestResumeListing`: 26 pruebas y subpruebas con V1 y otras 26 con V4 (`STORAGE_OSS_LOCATION=us-west-1`). El emulador no valida las firmas.

La aceptación de la firma solo puede confirmarse con OSS, según la [sección 7.1](#alibaba-cloud-oss). No se instaló ningún programa. Go descargó el SDK v3.0.2.
