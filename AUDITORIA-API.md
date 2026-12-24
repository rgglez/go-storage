# Auditoría funcional y plan de trabajo de go-storage v5

- **Fecha de corte:** 18 de diciembre de 2026
- **Revisión auditada:** `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062`
- **Alcance:** módulo principal, módulos auxiliares y 27 backends. Se excluye `services/example` del recuento de proveedores.
- **Estado inicial:** análisis terminado. Las correcciones y las pruebas permanentes del plan están pendientes.

## 1. Resumen ejecutivo

El problema más urgente es que algunas operaciones aceptan una solicitud y devuelven éxito después de ejecutar una acción distinta. En las pruebas locales, una escritura con desplazamiento truncó un archivo, una escritura en memoria guardó un solo byte de seis y una segunda fábrica de S3 heredó las credenciales de la primera. Además, cinco servicios fallaron con `panic` al inicializarlos, entre ellos `ocios`, clasificado como estable.

La recomendación es empezar por las fases 1 a 3. Estas fases establecen pruebas de conformidad, corrigen defectos comunes a todos los proveedores y protegen la integridad de los datos. Después conviene completar S3, OBS y Azure Blob como referencias para las operaciones avanzadas.

| Indicador en la revisión auditada | Resultado |
|---|---:|
| Backends analizados | 27 |
| Backends que compilan | 27 |
| Backends cuyo constructor produce `panic` | 5 |
| Operaciones de `Storager`, sin contar `String`, `Features` ni duplicar las variantes `WithContext` | 32 |
| Operaciones de `Storager` sin implementación habilitada en ningún backend | 10 |
| Backends con `Factory.FromMap` funcional | 0 |
| Backends que declaran las cuatro operaciones multipart | 4 |
| Backends que aceptan `PairContinuationToken` al listar | 5 |

Los cuatro backends que declaran el ciclo multipart completo son `cos`, `oss`, `qingstor` y `s3`. La declaración indica que el código generado dirige las llamadas a los métodos internos. La auditoría no comprobó esas operaciones contra los proveedores remotos.

## 2. Cómo retomar el trabajo

Este archivo reúne los hallazgos de la revisión de referencia y un plan que puede actualizarse entre sesiones. Las secciones 3 a 7 conservan la evidencia inicial. La sección 8 contiene las tareas y los criterios de cierre. Las secciones 9 a 11 recogen las pruebas, las estimaciones y la bitácora.

1. Consultar `git status --short`, `git rev-parse HEAD` y la última entrada de la bitácora. Si el código ha cambiado, revisar el historial de los archivos implicados y volver a comprobar el hallazgo.
2. Elegir una tarea pendiente por su identificador y revisar sus dependencias. El punto de partida recomendado es **F1.1**, seguido de **F1.2** y **F2.1**.
3. Convertir el caso observado en una prueba de regresión. Registrar qué falla antes del cambio y qué resultado se espera después.
4. Aplicar la corrección en la fuente correspondiente. Si cambia un generador, comprobar sus efectos en todos los módulos afectados.
5. Ejecutar las pruebas pertinentes, distinguir las omitidas de las ejecutadas y registrar las limitaciones del entorno.
6. Revisar si corresponde [actualizar la matriz](#21-actualizar-la-matriz-de-la-api) o [pedir pruebas con cuentas reales](#22-actualizar-help-wanted-en-contributingmd). Ambas revisiones son independientes.
7. Actualizar la casilla de la tarea y la bitácora. Si queda trabajo, indicar el siguiente paso concreto y los archivos relevantes. Una tarea parcialmente resuelta conserva la casilla abierta.

Los identificadores y los nombres de los símbolos permiten localizar cada tarea aunque cambien los números de línea. Las referencias a líneas corresponden a la revisión auditada.

### 2.1. Actualizar la matriz de la API

Regenerar [API-MATRIX.csv](docs/README/API-MATRIX.csv) cuando cambien las interfaces públicas, los proveedores, sus capacidades, el despacho generado, las implementaciones, los constructores o las tablas de interfaces de las [fichas de servicio](docs/README/services/). Hacerlo también si cambia el [comando de auditoría](internal/cmd/audit/). Si se modificaron los metadatos o el generador, regenerar primero cada adaptador afectado con `go generate -mod=readonly ./...` y `gofmt -w generated.go` desde su módulo.

Actualizar después las tablas de interfaces de las fichas, que también proceden de los metadatos. No editarlas a mano.

```bash
go run -mod=readonly ./internal/cmd/audit -docs
```

`TestPublishedCapabilities` se ejecuta con las pruebas normales de la raíz y falla si las tablas o las columnas del CSV obtenidas del código quedan desactualizadas. La columna `constructor` solo se comprueba al regenerar el CSV.

Desde la raíz, con las dependencias en caché, generar el CSV en un archivo temporal para conservar la matriz actual si falla alguna sonda.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
matriz=$(mktemp) &&
  go run -mod=readonly ./internal/cmd/audit > "$matriz" &&
  diff -u docs/README/API-MATRIX.csv "$matriz"
```

Si no hay diferencias, conservar el CSV actual. Si `diff` devuelve 1, revisar las filas modificadas con la tabla de columnas de **F1.1 y F1.2** en la sección 11. Investigar los cambios inesperados en las fuentes o en el entorno. Si falla la generación, descartar la salida parcial. Solo cuando las diferencias estén justificadas, ejecutar en la misma sesión de shell lo siguiente.

```bash
cp "$matriz" docs/README/API-MATRIX.csv &&
  go run -mod=readonly ./internal/cmd/audit > "$matriz" &&
  diff -u docs/README/API-MATRIX.csv "$matriz"
```

La segunda comparación debe quedar limpia. Incluir el CSV generado con los cambios que lo motivaron. La columna `feature` indica qué declara la instancia. La comprobación funcional se registra por separado en [ENTORNO-PRUEBAS.md](ENTORNO-PRUEBAS.md).

El CSV conserva `pending` en el almacenamiento de CephFS, FTP, HDFS e IPFS porque se genera sin conexión. La [prueba de CephFS](ENTORNO-PRUEBAS.md#2026-12-21--f55--cephfs) requiere un montaje del kernel de Linux. Cuando esté disponible `almacen_lab`, ejecutar también [las pruebas con los servidores locales](ENTORNO-PRUEBAS.md#2026-12-20--sondas-de-ftp-hdfs-e-ipfs). Cada módulo se activa por separado mediante su variable de integración.

### 2.2. Actualizar Help wanted en CONTRIBUTING.md

Al cambiar la cobertura de un proveedor, revisar la tabla [Checks that need provider access](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) de `## Help wanted`. Si quedan casos que requieren una cuenta real, añadir o actualizar en inglés la fila del proveedor, aunque la matriz siga igual.

- Dirigir el llamado a voluntarios que ya tengan acceso autorizado. Indicar qué se comprobó localmente, con qué emulador o simulación, y qué resultado concreto falta verificar en el servicio real.
- Enlazar los archivos de prueba desde `docs/README/` y comprobar los nombres de las pruebas, las variables de entorno y la opción de activación del módulo. Si falta una prueba ejecutable, pedir una reproducción con datos ficticios o una prueba de integración opcional.
- Advertir de costes, sobrescrituras o tareas de limpieza específicas. Seguir las [instrucciones para comunicar resultados](docs/README/CONTRIBUTING.md#running-and-reporting-a-check) sin solicitar credenciales ni contratar cuentas.
- Al recibir resultados, registrar la evidencia en [ENTORNO-PRUEBAS.md](ENTORNO-PRUEBAS.md) y retirar solo los casos ya verificados. Conservar los demás pedidos de la misma fila y comprobar los enlaces modificados.

## 3. Arquitectura y método de análisis

Se contrastaron [la arquitectura](docs/README/ARCHITECTURE.md), [las cadenas de conexión](docs/README/CONNECTION.md), [el README principal](README.md), [las fichas de los servicios](docs/README/services/), las interfaces públicas, los generadores, el código manual y las pruebas.

| Capa | Archivos de referencia | Qué determina |
|---|---|---|
| Contrato de la API | [types/operation.generated.go](types/operation.generated.go), [types/operation.deprecated.go](types/operation.deprecated.go) | Operaciones y firmas públicas, incluidas las interfaces antiguas. |
| Definiciones comunes | [definitions/operations.go](definitions/operations.go), [definitions/pairs.go](definitions/pairs.go), [definitions/features.go](definitions/features.go) | Semántica, parámetros y características comunes. |
| Capacidades del proveedor | `services/<servicio>/internal/cmd/meta.go`, por ejemplo [S3](services/s3/internal/cmd/meta.go) | Operaciones habilitadas, opciones admitidas y capacidades virtuales. |
| Generación | [definitions/gen_service.go](definitions/gen_service.go), [definitions/gen_op.go](definitions/gen_op.go), [definitions/gen_iterator.go](definitions/gen_iterator.go) | Implementación de fábricas, métodos públicos, validación de opciones, iteradores y stubs. |
| Ejecución | `generated.go`, `utils.go`, `storage.go`, `service.go` e `iterator.go` de cada servicio | Qué métodos se alcanzan realmente y qué estado reciben. |
| Conformidad | [tests/](tests/) y los paquetes de prueba de cada módulo | Qué comportamientos se verifican y qué pruebas se omiten según las capacidades declaradas. |

El generador proporciona métodos para las operaciones opcionales aunque el proveedor no las admita. Normalmente devuelven [`types.ErrNotImplemented`](types/error.go#L36). Las operaciones locales que carecen de resultado de error, como `Create` y `Metadata`, pueden devolver el valor cero. Por eso hay que comprobar la tabla de capacidades, el método generado, el constructor y la implementación interna antes de clasificar un hallazgo.

Se distinguen tres situaciones. Un **stub** deja la operación sin implementar. Una **implementación parcial** acepta la llamada, pero incumple parte del contrato. Una **discrepancia documental** anuncia una capacidad ausente o describe una interfaz anterior. Una operación opcional deshabilitada deliberadamente puede ser una limitación válida del proveedor.

## 4. Funcionalidades pendientes en el núcleo

### 4.1. Inicialización mediante mapas

**Prioridad P0 · F2.2.** [Factory](services/factory.go#L26) declara `FromMap` y [NewFactoryFromMap](services/factory.go#L122) lo invoca. Sin embargo, [el generador](definitions/gen_service.go#L435) emite el mismo stub en todos los servicios.

```go
func (f *Factory) FromMap(m map[string]interface{}) (err error) {
    return errors.New("FromMap not implemented")
}
```

Las pruebas reprodujeron ese error en los 27 backends. Hay que generar la asignación y la validación de claves y tipos, definir la precedencia de las opciones explícitas y probar entradas inválidas. `NewServicerFromMap` y `NewStoragerFromMap` figuran como trabajo futuro en el código. Su incorporación completaría la familia de constructores.

### 4.2. Registro de fábricas y aislamiento de configuración

**Prioridad P0 · F2.1.** El [registro global](services/factory.go#L66) almacena una instancia mutable por tipo de servicio. El [generador del registro](definitions/gen_service.go#L743) produce llamadas como `services.RegisterFactory(Type, &Factory{})`. Las funciones que recuperan la fábrica modifican esa misma instancia.

En una prueba con credenciales ficticias, la segunda fábrica S3 heredó las credenciales de la primera y cambió el nombre del bucket observado desde la primera referencia. El problema apareció con llamadas secuenciales. La concurrencia añade un riesgo de carreras que debe comprobarse con `go test -race`.

Se propone registrar constructores que entreguen instancias independientes, revisar la compatibilidad con los usuarios de `RegisterFactory` y probar el aislamiento de credenciales, endpoints, nombres, directorios y características.

### 4.3. Cadenas de conexión

**Prioridad P0 · F2.3.** La gramática de [CONNECTION.md](docs/README/CONNECTION.md#L41) difiere de la que aplica [la fábrica generada para S3](services/s3/generated.go#L193). Se probó el ejemplo documentado con datos ficticios.

```text
s3://my-bucket/data/?credential=hmac:ACCESS:SECRET&location=us-east-1
```

| Campo | Según la documentación | Resultado observado |
|---|---|---|
| `Endpoint` | Sin especificar | `my-bucket` |
| `Name` | `my-bucket` | `data` |
| `WorkDir` | `/data/` | `/` |

Además, `services.NewFactoryFromString("memory:")` produjo un `panic` al calcular el inicio de la cadena en [parseConn](services/factory.go#L219). La corrección debe validar el separador antes de indexar, definir una gramática canónica y establecer cómo se reconocerán las cadenas heredadas que contienen un endpoint. Los casos ambiguos requieren una regla explícita y pruebas de compatibilidad.

### 4.4. Valores predeterminados

**Prioridad P0 · F2.4.** La [arquitectura](docs/README/ARCHITECTURE.md) y el [ejemplo de cifrado del README](README.md#L375) describen `DefaultStoragePairs` y `DefaultServicePairs`. Las estructuras existen y los métodos generados consultan `s.defaultPairs`, pero falta la conexión entre la configuración inicial y las operaciones.

- Los ejemplos llaman a `WithDefaultStoragePairs`, un constructor ausente.
- Las fábricas no inicializan efectivamente las opciones predeterminadas de servicio y almacenamiento.
- En S3, `WithDefaultStorageClass` asigna un valor a la fábrica que no llega a las operaciones.

La corrección debe cubrir las opciones predeterminadas de cada operación, la precedencia de los valores explícitos y la propagación de parámetros como clase de almacenamiento y cifrado. Conviene comprobar los parámetros de la solicitud resultante. La mera presencia del valor en la fábrica resulta insuficiente.

Referencias de implementación en [definitions/metadata.go](definitions/metadata.go#L36) y [definitions/gen_service.go](definitions/gen_service.go#L712).

### 4.5. Iteradores y reanudación de listados

**Prioridad P0 · F2.5.** [El generador de iteradores](definitions/gen_iterator.go#L93) llama directamente a `it.o.Status.ContinuationToken()`. Algunos iteradores se crean con estado nulo. Se reprodujo un `panic` al consultar el token de un listado de [memory](services/memory/storage.go#L131). También hay iteradores con estado nulo en TAR, IPFS, Storj y los listados de contenedores de COS y GCS.

Solamente `fs`, `ftp`, `hdfs`, `onedrive` y `uss` declaran `PairContinuationToken`. Otros servicios, entre ellos S3, mantienen información interna de paginación sin aceptar el token mediante la misma API para reanudar un listado.

Hay que definir el resultado cuando la reanudación no esté disponible y documentar si el token señala una página o una posición dentro de ella. `Next()` también debe distinguir una página intermedia vacía del final de la iteración y evitar ciclos sin progreso.

### 4.6. Adaptadores de sistemas de archivos

**Prioridad P0 · F3.3.** Los adaptadores declaran compatibilidad con interfaces de la biblioteca estándar que todavía cumplen parcialmente.

| Operación | Hallazgo |
|---|---|
| [fs.Sub](pkg/fswrap/iofs.go#L128) | Ejecuta `panic("implement me")`. |
| [fs.File.Read](pkg/fswrap/iofs.go#L144) | El receptor por valor pierde el desplazamiento entre llamadas. |
| [http.File.Read](pkg/fswrap/httpfs.go#L62) | Tiene el mismo problema de persistencia del desplazamiento. |
| [http.File.Seek](pkg/fswrap/httpfs.go#L76) | Pierde el desplazamiento y calcula `SeekEnd` restando el valor proporcionado. |
| [http.File.Readdir](pkg/fswrap/httpfs.go#L91) | Vuelve a abrir el listado en cada llamada. |

En `fswrap.Fs`, dos lecturas consecutivas de dos bytes sobre `abcdef` devolvieron `ab` y `ab`. La segunda debería devolver `cd`. También se reprodujo el fallo de `fs.Sub`. Hay que verificar el final del archivo, los desplazamientos inválidos, las rutas relativas de subdirectorios y la continuidad de las lecturas de directorios.

## 5. Cobertura de los servicios

### 5.1. Cinco backends sin constructor funcional

Se invocó `services.NewStorager(Type)` en cada módulo. En los cinco casos se reprodujo `panic("implement me")`. Las operaciones básicas de sus archivos `storage.go` también son esqueletos.

| Backend | Estado en el README | Alcance inicial propuesto |
|---|---|---|
| [ocios](services/ocios/utils.go#L85) | Stable | Autenticación, región, buckets, lectura, escritura, eliminación, metadatos, paginación y multipart. |
| [cephfs](services/cephfs/utils.go#L87) | Beta | Conexión, autenticación, archivos, directorios, lectura por rangos y operaciones del sistema de archivos. |
| [us3](services/us3/utils.go#L89) | Beta | Autenticación, buckets, operaciones básicas, paginación y multipart. |
| [webdav](services/webdav/utils.go#L84) | Alpha | Autenticación, lectura, escritura, eliminación, listado, creación de directorios, copia y movimiento. |
| [zip](services/zip/utils.go#L84) | Alpha | Apertura, indexación, listado, lectura por rangos y metadatos en modo de solo lectura. |

El [README principal](README.md#L94) define Stable como apto para producción y probado mediante integración. La [ficha de OCI](docs/README/services/ocios.md) advierte que se trata de un stub, aunque anuncia tres interfaces. Es prioritario corregir esa clasificación y sustituir los fallos de inicialización por errores controlados mientras se completa cada proveedor.

### 5.2. Diferencias entre las fichas y las capacidades habilitadas

La tabla recoge las operaciones anunciadas cuya implementación pública falta o está deshabilitada. La clasificación procede de las fichas, los metadatos y el código generado. En los casos de soporte parcial, conviene especificar las operaciones disponibles individualmente.

| Servicio | Funciones pendientes o discrepancias |
|---|---|
| [azblob](docs/README/services/azblob.md) | Multipart y Copy. |
| [azfile](docs/README/services/azfile.md) | Servicer y Append. |
| [bos](docs/README/services/bos.md) | Multipart y Append. |
| [cos](docs/README/services/cos.md) | Append y Copy. |
| [dropbox](docs/README/services/dropbox.md) | Copy y Move. |
| [ftp](docs/README/services/ftp.md) | CreateDir. |
| [gcs](docs/README/services/gcs.md) | Multipart y Copy. |
| [gdrive](docs/README/services/gdrive.md) | Move. |
| [kodo](docs/README/services/kodo.md) | Multipart. |
| [minio](docs/README/services/minio.md) | Multipart. |
| [obs](docs/README/services/obs.md) | Multipart y Read. |
| [ocios](docs/README/services/ocios.md) | Servicer, Multipart y operaciones básicas. |
| [qingstor](docs/README/services/qingstor.md) | Reach. |
| [s3](docs/README/services/s3.md) | Copy y Reach. |
| [storj](docs/README/services/storj.md) | Servicer anunciado como parcial, sin operaciones habilitadas. |
| [us3](docs/README/services/us3.md) | Servicer, Multipart y operaciones básicas. |
| [uss](docs/README/services/uss.md) | Multipart. |

**S3.** La ficha anuncia `Copier`. Se confirmó que [Copy](services/s3/generated.go#L645) devuelve `ErrNotImplemented`.

**Huawei OBS.** Existe [una lectura interna](services/obs/storage.go#L205), pero [los metadatos](services/obs/internal/cmd/meta.go#L52) fijan `Read: false`. [La API pública](services/obs/generated.go#L1082) devuelve `ErrNotImplemented`. Antes de habilitarla hay que completar la lectura por rangos y el cierre del cuerpo de la respuesta.

**FTP.** El método interno [createDir](services/ftp/storage.go#L59) carece del parámetro de opciones que espera el generador. La capacidad está deshabilitada.

**Reach.** El [README](README.md#L256) y las fichas de S3 y QingStor mencionan `Reacher` y `Reach()`. Esa interfaz ya no existe en la API actual. Hay que decidir si se recupera para generar URL públicas o se retira de la documentación. Una URL pública y una URL firmada con caducidad tienen semánticas diferentes.

## 6. Operaciones sin implementación habilitada en ningún backend

Al comparar [Storager](types/operation.generated.go#L102) con las capacidades de los 27 módulos, se identificaron diez operaciones sin proveedor habilitado.

| Grupo | Operaciones |
|---|---|
| Block | `CreateBlock`, `WriteBlock`, `ListBlock`, `CombineBlock` |
| Page | `CreatePage`, `WritePage` |
| Firma HTTP de eliminación | `QuerySignHTTPDelete` |
| Firma HTTP de multipart | `QuerySignHTTPCreateMultipart`, `QuerySignHTTPListMultipart`, `QuerySignHTTPCompleteMultipart` |

### 6.1. Block y Page

Azure Blob es el candidato propuesto para la primera implementación. El módulo ya admite Append. Conviene verificar los requisitos de la versión del SDK utilizada y desarrollar primero el ciclo de bloques en el orden de la tabla. Después se pueden incorporar la creación de objetos de páginas y la escritura por desplazamiento. Cada grupo necesita una suite de conformidad propia.

### 6.2. Firmas HTTP

[S3](services/s3/storage.go#L479) contiene cuatro métodos internos que devuelven `ErrCapabilityInsufficient`. Sus capacidades públicas están deshabilitadas. La firma de escritura de una parte sí está habilitada en S3 y es distinta de las tres operaciones multipart pendientes de la tabla.

En [IPFS](services/ipfs/storage.go#L138) hay métodos internos de firma de eliminación y escritura que ejecutan `panic`. [QingStor](services/qingstor/storage.go#L532) tiene un caso equivalente para la eliminación. Los métodos públicos generados devuelven `ErrNotImplemented` antes de alcanzar esos cuerpos. Esta distinción evita confundir estos casos con los cinco constructores que sí fallan al llamarlos.

Antes de habilitar cada firma, comprobar la versión del SDK, el soporte del proveedor y los requisitos de la solicitud resultante. Registrar las limitaciones verificadas. En IPFS, revisar además si la URL de lectura del gateway cumple la semántica de firma y caducidad que espera el consumidor.

## 7. Defectos en funcionalidades existentes

**Reproducido** indica que se observó el resultado en una prueba local. **Inspección** indica que el hallazgo procede de la lectura del código y requiere una prueba específica.

| Módulo y operación | Caso observado | Evidencia |
|---|---|---|
| [memory.Write](services/memory/storage.go#L201) | Con `iotest.OneByteReader` y seis bytes de entrada, la operación devolvió `1, nil` y guardó un solo byte. | Reproducido |
| [memory.Move](services/memory/storage.go#L141) | Al mover `a/x` a `b/y`, devolvió éxito, creó `a/y` y dejó `b/y` inexistente. | Reproducido |
| [memory.Read](services/memory/storage.go#L161) | Pedir diez bytes de un objeto de seis produjo un `panic` por índices fuera de rango. | Reproducido |
| [memory.WriteAppend](services/memory/storage.go#L238) | Usa una sola lectura y descarta el error devuelto por el lector. | Inspección |
| [fs.Write](services/fs/storage.go#L365) | Escribir `XY` con `WithOffset(2)` sobre `abcdef` dejó únicamente `XY`. | Reproducido |
| [tar.Read](services/tar/storage.go#L45) | Leer `world!` desde el desplazamiento 1 con tamaño 2 devolvió los seis bytes en lugar de `or`. También se ignora el callback y un error de `Seek` provoca `panic`. | Rangos reproducidos. Callback y error por inspección. |
| [tar.List](services/tar/storage.go#L32) | `List("dir/")` también devolvió `world.txt`, situado fuera del prefijo. | Reproducido |
| [tar.NewStorager](services/tar/utils.go#L95) | El [ejemplo con WithName](docs/README/services/tar.md) falló por protocolo no admitido. El constructor utiliza `Endpoint` con protocolo de archivo. | Reproducido |
| [onedrive.Read](services/onedrive/storage.go#L108) | Construye un lector limitado y con callback, pero copia desde el lector original. | Inspección |
| [uss.Read](services/uss/storage.go#L244) | Acepta el desplazamiento sin aplicarlo a la descarga. | Inspección |

TAR se anuncia como servicio de solo lectura. Los métodos internos de creación, eliminación, metadatos y escritura contienen stubs, pero sus capacidades están deshabilitadas. El alcance prioritario es garantizar la lectura y el listado documentados. Para `fs`, la implementación [específica de JavaScript](services/fs/readdir_js.go#L22) de `listDirNext` también contiene un stub. La verificación local se hizo en Linux.

### 7.1. Inicialización de Features

Por inspección, los siguientes constructores no asignan a la instancia el conjunto de características que genera su fábrica.

| Backend | Instancia afectada | Constructor |
|---|---|---|
| Azure Blob | `Service` | [newService](services/azblob/utils.go#L123) |
| BOS | `Service` | [newService](services/bos/utils.go#L107) |
| FTP | `Storage` | [newStorage](services/ftp/utils.go#L80) |
| OneDrive | `Storage` | [newStorage](services/onedrive/utils.go#L95) |

Como consecuencia, `Features()` puede informar que todas las operaciones están deshabilitadas. La [suite común](tests/storager.go#L43) utiliza esas banderas para omitir pruebas. Una ejecución satisfactoria puede encubrir la ausencia de cobertura. Hay que comparar las capacidades esperadas con las que devuelve la instancia ya construida y probar por separado las opciones virtuales activadas y desactivadas.

También se observó que `services.NewServicer("fs")` devuelve una instancia sin operaciones habilitadas y sin error. Conviene revisar el comportamiento de los servicios que solo ofrecen `Storager` frente al contrato de [Factory.NewServicer](services/factory.go#L47).

## 8. Plan de acción

Se propone conservar la compatibilidad con la API v5 y documentar las decisiones que puedan afectar a consumidores existentes. P0 agrupa los riesgos de integridad, aislamiento y funcionamiento del núcleo. P1 cubre las capacidades anunciadas de mayor alcance. P2 incluye ampliaciones y operaciones especializadas. Las prioridades y estimaciones son orientativas.

### Fase 1. Establecer una base de verificación

**P0 · Esfuerzo medio · 3 a 5 días-persona.**

- [x] **F1.1** Generar una matriz por servicio y operación que compare documentación, `meta.go`, método público generado, implementación interna y `Features()` de la instancia. Distinguir capacidades condicionales y comprobaciones pendientes.
- [x] **F1.2** Crear pruebas de inicialización y de detección de stubs alcanzables. Incluir constructores, métodos con `panic`, errores de capacidad y retornos vacíos de operaciones locales.
- [x] **F1.3** Ejecutar compilación y pruebas por módulo en CI. Separar resultados satisfactorios, fallidos y omitidos, con la razón de cada omisión. [Informe por módulo](#2026-12-23--f13--pruebas-por-módulo-en-ci).

**Cierre.** El informe automatizado cubre los 27 proveedores, reproduce las discrepancias conocidas y permite identificar qué operaciones se ejecutaron realmente.

### Fase 2. Completar el núcleo y los generadores

**P0 · Esfuerzo alto · 8 a 15 días-persona.**

- [x] **F2.1** Aislar las instancias de `Factory` y probar llamadas sucesivas y concurrentes.
- [x] **F2.2** Implementar `FromMap`, validar tipos y claves y completar `NewServicerFromMap` y `NewStoragerFromMap`.
- [x] **F2.3** Corregir `parseConn` y la interpretación de las cadenas en el generador. Probar cadenas documentadas, heredadas, ambiguas e incompletas.
- [x] **F2.4** Conectar las opciones predeterminadas de servicio y almacenamiento con las operaciones. Verificar la precedencia y las solicitudes resultantes.
- [x] **F2.5** Corregir iteradores con estado nulo, páginas vacías y reanudación. Especificar qué devuelve el token cuando el proveedor no admite reanudación.
- [x] **F2.6** Corregir `Features()` en los cuatro constructores de la sección 7.1. Normalizar los errores de capacidades ausentes y reemplazar los cinco fallos de inicialización de la sección 5.1 por errores controlados.
- [x] **F2.7** Regenerar los artefactos afectados desde [definitions/](definitions/) y los metadatos de cada servicio. Revisar las diferencias y comprobar que una segunda generación no introduce cambios adicionales.

**Cierre.** Las fábricas no comparten configuración, los ejemplos de conexión y mapas producen los campos esperados, las operaciones reciben las opciones correctas y la matriz de F1.1 refleja las capacidades reales. Los paquetes afectados pasan las pruebas con el detector de carreras.

### Fase 3. Garantizar la integridad de las operaciones existentes

**P0 · Esfuerzo medio · 5 a 10 días-persona.**

- [x] **F3.1** Corregir lecturas, escrituras parciales, errores de append, movimientos entre directorios y validación de rangos en `memory`.
- [x] **F3.2** Resolver la escritura con desplazamiento en `fs`. Si no se admite la opción, rechazarla antes de modificar el archivo. Revisar el listado en JavaScript si se mantiene esa plataforma.
- [x] **F3.3** Completar `fswrap` y probar `Sub`, `Read`, `Seek`, `Readdir` y el comportamiento al final del archivo.
- [x] **F3.4** Completar TAR en modo de solo lectura, incluyendo la apertura documentada, prefijos, rangos, callbacks y errores de acceso al archivo.
- [x] **F3.5** Corregir OneDrive y USS. Auditar las demás opciones aceptadas pero ignoradas, el cierre de recursos, la cancelación por contexto y la propagación de errores.

**Cierre.** Cada caso de la sección 7 dispone de una prueba de regresión. Las operaciones exitosas conservan el contenido y los metadatos prometidos. Una opción no soportada no ocasiona modificaciones destructivas.

### Fase 4. Completar los principales servicios existentes

**P1 · Esfuerzo alto · 20 a 40 días-persona.** Usar la matriz de F1.1 y las correcciones de las fases 2 y 3. Verificar para cada operación si el proveedor y la versión del SDK pueden cumplir el contrato.

- [x] **F4.1** S3. Implementar Copy, comprobar los valores predeterminados y la reanudación, y evaluar las firmas pendientes junto con F6.2.
- [x] **F4.2** OBS. Completar y habilitar Read, probar rangos y cierre de recursos e implementar multipart.
- [x] **F4.3** Azure Blob. Completar Copy y multipart. Coordinar Block y Page con F6.1.
- [x] **F4.4** GCS. Completar Copy y evaluar cómo ofrecer el ciclo multipart con la semántica de la API.
- [x] **F4.5** MinIO. Implementar multipart y verificar las operaciones compatibles con S3.
- [x] **F4.6** COS. Completar Copy y Append.
- [x] **F4.7** FTP. Adaptar la firma de `createDir`, habilitarla y verificar las características de la instancia.
- [x] **F4.8** Dropbox y Google Drive. Completar Copy y Move en Dropbox y Move en Google Drive.
- [x] **F4.9** BOS, Kodo y USS. Completar multipart y evaluar Append en BOS.
- [x] **F4.10** Azure Files y Storj. Resolver el alcance de Servicer y la disponibilidad de Append en Azure Files.

**Cierre.** Cada capacidad anunciada queda respaldada por una prueba o se documenta la limitación comprobada y se corrige su clasificación. Registrar por separado cualquier decisión de retirar una promesa de la documentación.

### Fase 5. Implementar los cinco backends pendientes

**P1/P2 · Esfuerzo muy alto · 30 a 55 días-persona.** Se propone un cambio independiente por servicio, con el alcance de la sección 5.1.

- [x] **F5.1** OCI Object Storage. Dar prioridad a la discrepancia con su clasificación estable.
- [x] **F5.2** ZIP. Aprovechar los casos de TAR para las pruebas locales de archivos de solo lectura.
- [x] **F5.3** WebDAV. Verificar la interoperabilidad contra un servidor de pruebas.
- [x] **F5.4** US3. Cubrir la administración de buckets y las operaciones de objetos.
- [x] **F5.5** CephFS. Resolver las dependencias y preparar un entorno de integración específico.

**Cierre por servicio.** La configuración documentada permite construir el cliente. Las entradas inválidas producen errores controlados, las operaciones habilitadas pasan sus pruebas de conformidad y queda registrada la integración efectivamente realizada.

### Fase 6. Completar las operaciones avanzadas

**P2 · Esfuerzo alto · 8 a 15 días-persona adicionales.**

- [x] **F6.1** Crear las suites Block y Page e implementar los ciclos de la sección 6.1 comenzando por Azure Blob.
- [x] **F6.2** Completar las firmas HTTP de eliminación y multipart donde sean viables. Comprobar método, URL, cabeceras, caducidad y ejecución de la solicitud.
- [x] **F6.3** Resolver el futuro de `Reach` y actualizar los ejemplos y las fichas afectadas.
- [x] **F6.4** Ampliar la reanudación de listados a los proveedores que puedan respetar el contrato establecido en F2.5. [OSS, OBS y Azure Blob verificados en local](#2026-12-22--f64--reanudación-en-oss-obs-y-azure-blob). [GCS, Google Drive, Dropbox y Azure Files verificados en local](#2026-12-22--f64--reanudación-en-gcs-google-drive-dropbox-y-azure-files). [Dropbox verificado también con cuenta real](ENTORNO-PRUEBAS.md#2026-12-22--f64--integración-con-dropbox). [Revisión de los demás adaptadores y límites por modo](#2026-12-23--f64--cierre-de-la-reanudación-de-listados).
- [x] **F6.5** Revisar los `CommitAppend` vacíos en Azure Blob, FS, Memory, OSS y QingStor. Verificar si la escritura se confirma inmediatamente y documentar cuándo es válido que la confirmación no haga trabajo adicional. [Revisión y límites](#2026-12-23--f65--confirmación-de-los-anexados).
- [x] **F6.6** Revisar [types/interceptor.go](types/interceptor.go), actualmente sin integración con los métodos generados. Definir el alcance y probar el aislamiento de las llamadas concurrentes antes de incorporarlo. [Alcance y corrección](#2026-12-23--f66--alcance-de-los-interceptores).

**Cierre.** Cada operación avanzada tiene semántica documentada, pruebas y una lista de proveedores compatibles. Las limitaciones restantes se distinguen de las implementaciones incompletas.

### Fase 7. Sincronizar documentación y publicación

**Transversal · Esfuerzo medio · 4 a 7 días-persona.** Actualizar la documentación al cerrar cada tarea. La reclasificación de los servicios que fallan al iniciarse puede hacerse desde la primera fase.

- [x] **F7.1** Generar las tablas de capacidades a partir de los metadatos y comprobarlas contra la matriz de F1.1. [Generación y diferencias corregidas](#2026-12-23--f71--tablas-de-capacidades).
- [x] **F7.2** Corregir ejemplos con firmas obsoletas, opciones inexistentes o cadenas incompatibles. Compilar los ejemplos en CI. [Comprobación y correcciones](#2026-12-23--f72--ejemplos-de-la-documentación).
- [x] **F7.3** Establecer criterios verificables para Alpha, Beta y Stable. Documentar restricciones y pruebas de integración por proveedor. [Criterios y clasificación](#2026-12-23--f73--estado-de-los-servicios).
- [x] **F7.4** Preparar la publicación del núcleo y los submódulos respetando sus dependencias y [el procedimiento de versionado](docs/README/TAGS_AND_SUBMODULES.md). Registrar las versiones publicadas cuando corresponda. [Preparación y versiones previstas](#2026-12-23--f74--preparación-de-la-publicación). La publicación queda pendiente.

**Cierre.** La documentación coincide con los módulos publicados, los ejemplos compilan y cada clasificación de madurez tiene evidencia verificable.

## 9. Estrategia de pruebas y reproducción

### 9.1. Suites compartidas propuestas

La estructura actual de [tests/](tests/) permite compartir pruebas de conformidad entre proveedores. Los siguientes archivos forman parte del plan y todavía no existen en la revisión inicial.

| Archivo propuesto | Cobertura |
|---|---|
| `tests/factory.go` | Mapas, cadenas de conexión, aislamiento y concurrencia. |
| `tests/features.go` | Correspondencia entre capacidades declaradas, métodos públicos e instancias construidas. |
| `tests/default_pairs.go` | Valores predeterminados y precedencia de las opciones. |
| `tests/iterator.go` | Paginación, reanudación, estado nulo y páginas intermedias vacías. |
| `tests/blocker.go` | Ciclo de vida de bloques. |
| `tests/pager.go` | Escritura aleatoria por páginas. |
| `tests/servicer.go` | Administración de contenedores. |
| `tests/context.go` | Cancelación y vencimiento de operaciones. |
| `tests/partial_io.go` | Lecturas parciales, rangos y propagación de errores. |

La CI debería informar por separado de la compilación de cada módulo, las pruebas unitarias sin servicios externos, las pruebas de conformidad con servicios locales o emulados y las pruebas de integración con proveedores reales. Las suites compartidas necesitan una función de prueba en cada módulo que las invoque. Revisar las condiciones de `Skip`, las variables de entorno y las capacidades antes de interpretar un resultado satisfactorio.

### 9.2. Comandos de comprobación local

Ejecutar desde la raíz del repositorio con Go disponible en el `PATH`. En la auditoría se utilizó Go 1.27.1 en Linux. El módulo principal y los servicios tienen archivos `go.mod` independientes. Un `go test ./...` en la raíz no recorre automáticamente los módulos anidados.

Este bloque permite repetir la comprobación del núcleo, las pruebas locales y la compilación por proveedor. `-buildvcs=false` permite ejecutarlo también en una copia de las fuentes sin el directorio Git. `-mod=readonly` evita actualizaciones automáticas de `go.mod`.

```bash
set -e
go version
git status --short
git rev-parse HEAD
go test -buildvcs=false -mod=readonly ./...

for modulo in credential endpoint services/memory services/tar services/fs; do
    (cd "$modulo" && go test -buildvcs=false -mod=readonly ./...)
done

(
    cd services/fs
    STORAGE_FS_INTEGRATION_TEST=on go test -buildvcs=false -mod=readonly -count=1 ./tests
)

for archivo in services/*/go.mod; do
    modulo=${archivo%/go.mod}
    if [ "$modulo" = services/example ]; then
        continue
    fi
    printf 'Compilando %s\n' "$modulo"
    (cd "$modulo" && go build -buildvcs=false -mod=readonly ./...)
done
```

Para las correcciones de concurrencia, ejecutar también `go test -race -count=1 ./...` en cada módulo afectado que disponga del entorno necesario. Para conocer las pruebas omitidas, usar `go test -v -count=1` o procesar la salida de `go test -json`. En proveedores remotos, revisar primero el paquete de integración y utilizar recursos de prueba apropiados para las operaciones de creación y eliminación.

### 9.3. Generación y revisión de cambios

El núcleo genera las interfaces y estructuras compartidas. Los proveedores generan sus adaptadores desde sus propios módulos. Cuando una tarea lo requiera, comenzar por la definición o el generador y regenerar después los módulos afectados. Por ejemplo, para un cambio común que repercuta en S3 se puede usar la siguiente secuencia desde la raíz.

```bash
go generate ./...
(cd services/s3 && go generate ./...)
git status --short
git diff --stat
git diff --check
```

El ejemplo de S3 debe extenderse a todos los módulos afectados por un cambio común. Revisar los [objetivos del Makefile principal](Makefile) y [los del servicio](services/s3/Makefile) antes de usarlos. Algunos ejecutan `go mod tidy`, regeneran código, reformatean archivos o escriben informes de cobertura. Separar esos efectos de la corrección funcional para facilitar su revisión.

### 9.4. Verificación efectuada durante la auditoría

| Comprobación | Resultado inicial |
|---|---|
| Compilación individual de los 27 servicios | Satisfactoria. |
| Pruebas del módulo principal | Satisfactorias. |
| Pruebas de `credential` y `endpoint` | Satisfactorias. |
| Pruebas de `memory`, `tar` y `fs` | Satisfactorias. |
| Integración local de `fs` con `STORAGE_FS_INTEGRATION_TEST=on` | Satisfactoria. |
| Comprobaciones adicionales de fábricas, constructores y operaciones locales | Reprodujeron los defectos descritos en las secciones 4, 5 y 7. |
| Integración contra servicios cloud reales | No ejecutada. |
| Detector de carreras y plataformas distintas de Linux | Pendientes de verificación. |

La auditoría se realizó sobre una copia temporal de las fuentes. Las comprobaciones adicionales fueron diagnósticas y no se incorporaron al repositorio. Los comandos de la sección 9.2 ejecutan las suites existentes. Para conservar los casos nuevos hay que convertir las observaciones en pruebas de regresión con aserciones explícitas.

Para reconstruir las comprobaciones de las fábricas, importar el paquete del servicio para activar su registro y llamar a `services.NewFactoryFromMap(Type, map[string]interface{}{})` en cada módulo. En S3, crear primero la fábrica con la cadena de la sección 4.3 y después llamar a `services.NewFactory(Type, pairs.WithName("other"))`. Comprobar la identidad de las instancias, el nombre original y la ausencia de credenciales heredadas, sin imprimir secretos. Para TAR, reutilizar los archivos de prueba de [storage_test.go](services/tar/storage_test.go) y aplicar los casos de la sección 7.

## 10. Estimación preliminar

La estimación supone un desarrollador con experiencia en Go y almacenamiento de objetos, con acceso a los entornos de integración necesarios. Las tareas compartidas entre las fases 4 y 6 se contabilizan una sola vez. Los intervalos sirven para planificación inicial y deben revisarse al completar la matriz de F1.1.

| Fase | Días-persona |
|---|---:|
| 1. Base de verificación | 3–5 |
| 2. Núcleo y generadores | 8–15 |
| 3. Integridad de operaciones existentes | 5–10 |
| 4. Servicios existentes | 20–40 |
| 5. Cinco backends pendientes | 30–55 |
| 6. Operaciones avanzadas adicionales | 8–15 |
| 7. Documentación y publicación | 4–7 |
| **Total orientativo** | **78–147** |

Las tres primeras fases suman **16–30 días-persona**. La disponibilidad de infraestructura, las limitaciones de los SDK y las decisiones de compatibilidad pueden modificar considerablemente el esfuerzo. La prioridad de esas fases responde al riesgo de mezclar configuraciones, perder datos o dar por probadas capacidades que las suites omiten.

## 11. Bitácora de continuidad

### 2026-12-18 · Auditoría inicial

- **Revisión analizada:** `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062`.
- **Resultado:** se documentaron la arquitectura, los hallazgos, los casos de reproducción, las siete fases y los criterios de cierre. La auditoría no modificó código ni incorporó pruebas permanentes.
- **Verificación:** véase la sección 9.4. Los resultados de los proveedores remotos se limitan al análisis del código y a las comprobaciones locales de sus interfaces.
- **Siguiente paso:** iniciar F1.1. Comparar primero S3, OBS, Memory, TAR y OCI para cubrir una operación deshabilitada, una implementación inaccesible, un proveedor local, un formato de solo lectura y un constructor incompleto. Extender la matriz a los 27 servicios.

### Plantilla para las próximas sesiones

Copiar esta plantilla al final del archivo al registrar un avance. Conservar las entradas anteriores para distinguir la evidencia inicial de los resultados posteriores.

```markdown
### AAAA-MM-DD · Identificador y descripción de la tarea

- **Estado:** en curso, bloqueada o completada.
- **Revisión de partida y cambios:** commit de referencia, archivos afectados y cambios locales relevantes.
- **Hallazgo y decisión:** comportamiento anterior, resultado esperado y criterio adoptado.
- **Verificación:** comandos, resultados, pruebas omitidas y motivo.
- **Pendientes o bloqueos:** dependencias, decisiones abiertas o entorno necesario.
- **Siguiente paso:** acción concreta, tarea relacionada y punto del código donde continuar.
```

### 2026-12-18 · Primera ejecución sin instalaciones

Se partió de `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062`. Los dos informes ya estaban en el directorio de trabajo sin seguimiento de Git. Las secciones 3 a 7 y 9.4 describen la revisión inicial.

#### F1.1 y F1.2 · Matriz y pruebas de regresión

La [matriz de la API](docs/README/API-MATRIX.csv) contiene 27 proveedores por 4 operaciones de `Service` y 32 de `Storage`. Las 972 combinaciones se complementan con dos filas de `Reach` en S3 y QingStor. El [comando de auditoría](internal/cmd/audit/) lee las fichas y el árbol sintáctico de Go. Compila una comprobación temporal en cada módulo con datos ficticios. Para repetirla desde la raíz con la caché de módulos disponible, ejecutar estos comandos.

```bash
export PATH="/usr/local/go/bin:$PATH" GOPROXY=off
go run -mod=readonly ./internal/cmd/audit > /tmp/go-storage-matrix.csv
diff -u docs/README/API-MATRIX.csv /tmp/go-storage-matrix.csv
STORAGE_AUDIT_TEST=on GOFLAGS=-race go test -mod=readonly -count=1 -v ./...
(cd services/s3 && go test -mod=readonly -count=1 -race .)
(cd services/ftp && go test -mod=readonly -count=1 -race -run '^TestStorageFeatures$' .)
```

| Columna | Interpretación |
|---|---|
| `docs` | Grupo y estado de la fila de la ficha que enumera la operación. `Storager` agrupa las siete operaciones básicas. Una celda vacía indica que la tabla no la enumera. |
| `meta` | Bandera de la operación en `internal/cmd/meta.go`. |
| `public` | El método generado delega, devuelve un error o un valor cero, o está ausente. Se sigue la variante `WithContext` cuando corresponde. |
| `internal` | Clasificación del cuerpo de la función interna. `body` solo indica que se encontró código. El análisis no sigue llamadas auxiliares. Los cinco `CommitAppend` vacíos son válidos según la [revisión de F6.5](#2026-12-23--f65--confirmación-de-los-anexados). |
| `virtual` | Banderas virtuales consultadas directamente en la operación. Pueden afectar al resultado o a la disponibilidad. |
| `constructor`, `feature` | Resultado de inicializar la instancia y bandera obtenida con `Features()` sin opciones virtuales. Una bandera vacía carece de medición. Un constructor válido puede devolver una instancia sin operaciones habilitadas. |

La matriz reproduce `Copy` deshabilitado en S3, el cuerpo de `Read` inaccesible en OBS y el retorno vacío de `Create` y `Metadata` en TAR. Se verificaron las 108 banderas de servicio y 544 de almacenamiento disponibles en la ejecución automática. Coincidieron con los metadatos tras las correcciones. FTP se comprobó por separado mediante una simulación del inicio de sesión. La matriz no ejecuta transferencias ni certifica integraciones remotas.

#### F2.1 y F2.7 · Aislamiento y generación

La prueba de S3 reprodujo la modificación de la primera fábrica, la herencia de configuración y carreras en `WithPairs`. El [registro](services/factory.go) ahora crea una instancia por llamada. `RegisterFactory` conserva su firma y copia superficialmente los valores iniciales. Los proveedores con configuraciones predeterminadas que contengan referencias mutables pueden reservarlas por instancia con `RegisterFactoryConstructor`. Las pruebas cubren la configuración por pares, cadena y mapa mediante una fábrica de prueba, además de 32 llamadas concurrentes y las opciones virtuales de S3 activadas y desactivadas.

Se generaron dos veces los archivos del núcleo, el ejemplo de `definitions/tests` y los adaptadores de los 27 proveedores y `services/example` en una copia temporal. La segunda generación fue estable. Solo se incorporaron los cambios de los iteradores y TAR. En OSS se comprobó la equivalencia tras aplicar `gofmt` en la copia y se conservó el formato original.

#### F3.1 a F3.4 · Operaciones locales

- En `memory`, la lectura de un byte por llamada dejaba solo un byte guardado. Ahora se valida toda la entrada antes de sustituir o ampliar el objeto. Los errores preservan el contenido anterior. Los rangos negativos fallan, los excesivos se limitan al contenido y los movimientos actualizan el directorio y el nombre.
- En `fs`, la escritura con desplazamiento abre el archivo sin truncarlo. La prueba comprueba que escribir `XY` desde 2 sobre `abcdef` produce `abXYef`. Se sustituyó el `panic` del listado para JavaScript y se comprobó con Go/Wasm en Node.js.
- Los adaptadores de `pkg/fswrap` conservan el desplazamiento y el iterador de directorios. Las pruebas en `services/memory/fswrap_test.go` cubren lecturas sucesivas, fin de archivo, búsquedas inválidas, subdirectorios y `Readdir`.
- TAR acepta `WithName`, la cadena documentada y el endpoint de archivo anterior. Un endpoint explícito tiene prioridad. Cada lectura usa una sección independiente, limitada a la entrada. La prueba de rango devuelve `or` también en el callback. El archivo cerrado produce un error y el listado respeta el prefijo.

#### Trabajo parcial y continuidad

- **F2.3** ya rechaza separadores incompletos como `memory:`. Quedan la gramática general y la compatibilidad con endpoints heredados, incluido el caso S3 de la sección 4.3.
- **F2.5** devuelve un token vacío sin estado, consume páginas intermedias vacías y conserva la última página con datos. Se eligió un límite de 100 páginas vacías consecutivas antes de devolver `io.ErrNoProgress`. Queda validar la reanudación por proveedor.
- **F2.6** corrigió las cuatro inicializaciones de características y sustituyó los cinco fallos de construcción por errores compatibles con `types.ErrNotImplemented`. El README y las fichas identifican estos cinco módulos como stubs. Siguen pendientes las implementaciones y la normalización de `NewServicer` para proveedores sin operaciones de servicio.
- La [bitácora del entorno](ENTORNO-PRUEBAS.md#83-registro-de-nuevas-ejecuciones) distingue las ejecuciones, omisiones y limitaciones de OSS. F1.3 requiere integrar los resultados en CI.
- **Siguiente paso.** Iniciar F2.2 en `definitions/gen_service.go` y `services/factory.go` con pruebas de claves, tipos y precedencia. El ensayo de aislamiento con mapa emplea una fábrica de prueba. Los 27 métodos generados `FromMap` siguen pendientes. Después, continuar F2.3 a F2.6 y F3.5.

### 2026-12-18 · F2.2 · Inicialización mediante mapas

**Completada** sobre `9ba44a14c0eebd4ea9e5129e0d5c4358b694f062` y los cambios locales de la primera ejecución. Las pruebas de [la fábrica de referencia](definitions/tests/factory_test.go) reprodujeron el error `FromMap not implemented` antes de la corrección.

El [generador](definitions/gen_service.go) usa las opciones normalizadas de cada fábrica, incluidas las virtuales y las predeterminadas. Valida cada clave y su tipo Go exacto antes de confirmar los cambios. Un mapa vacío o nulo conserva los campos existentes. Una clave desconocida produce `PairUnsupportedError` y un tipo incorrecto permite comprobar `ErrRestrictionDissatisfied` con `errors.Is`. Los errores de validación omiten los valores.

[NewFactoryFromMap, NewServicerFromMap y NewStoragerFromMap](services/factory.go) validan el mapa completo y después aplican los pares explícitos en orden. Prevalece el último par reconocido. Por compatibilidad, `WithPairs` sigue ignorando claves ajenas a la fábrica. Los dos constructores nuevos devuelven una interfaz nula si falla la inicialización del proveedor. La [arquitectura](docs/README/ARCHITECTURE.md#map-options-and-precedence) recoge las reglas y un ejemplo.

Las 27 fábricas pasaron las comprobaciones sin red de mapa vacío, asignación de `work_dir`, precedencia, aislamiento, clave desconocida y tipo incorrecto. Se comprobaron además los tipos específicos de Kodo y QingStor, ambos constructores de S3 sin solicitudes a AWS y una escritura en el directorio configurado mediante mapa en FS. La segunda generación de los 27 módulos, el ejemplo y la fábrica de referencia produjo archivos idénticos. La matriz de operaciones permaneció sin cambios. Véanse las [pruebas y limitaciones](ENTORNO-PRUEBAS.md#2026-12-18--f22--pruebas-de-configuración-mediante-mapas).

**Siguiente paso.** Retomar F2.3 con el caso S3 de la sección 4.3 en `definitions/gen_service.go`, las pruebas de `definitions/tests` y la gramática de `docs/README/CONNECTION.md`. La asignación de opciones predeterminadas a la fábrica queda cubierta por F2.2. Su aplicación a las solicitudes corresponde a F2.4.

### 2026-12-18 · F2.3 · Cadenas de conexión

**Completada** en `maintenance/api-audit` sobre `bef23d6`. Antes del cambio, la [prueba de S3](services/s3/factory_test.go) reprodujo el caso de la sección 4.3. La [fábrica de referencia](definitions/tests/connstr_test.go) también produjo un `panic` con `bucket?endpoint=https://example.com:9000&credential=a+b%26c=d/e?f` al usar sobre la ruta un índice calculado con la consulta incluida.

[parseConn](services/factory.go) valida el esquema y el separador. El [generador](definitions/gen_service.go) deriva los tipos aceptados de las opciones de cada fábrica. El [analizador común](services/connection.go) separa primero la consulta y conserva la ruta específica de TAR. El ejemplo de S3 produce `Name = "my-bucket"`, `WorkDir = "/data/"` y un endpoint vacío. Las opciones de la consulta prevalecen sobre la ruta y los pares explícitos se aplican al final.

**Compatibilidad.** En proveedores con contenedor, un primer componente sin `@` ni `:` se interpreta como nombre, aunque contenga puntos. Para migrar un host ambiguo hay que pasarlo mediante `?endpoint=...`. Se admiten las variantes heredadas con credencial y endpoint, protocolo o puerto. Se documentaron las [reglas y ejemplos de migración](docs/README/CONNECTION.md#names-paths-and-legacy-endpoints). Las opciones desconocidas o mal formadas devuelven un error compatible con `ErrConnectionStringInvalid`. Las pruebas cubren también la precedencia, los valores booleanos falsos y la ausencia de valores sensibles en los errores de análisis.

Las 27 fábricas pasaron las pruebas de cadenas y mapas. La segunda generación produjo archivos idénticos y la matriz de operaciones se mantuvo sin cambios. Véanse los [resultados y las limitaciones](ENTORNO-PRUEBAS.md#2026-12-18--f23--pruebas-de-cadenas-de-conexión).

**Siguiente paso.** En F2.4, reproducir con una operación de escritura el caso de la sección 4.4. Revisar cómo [el generador](definitions/gen_service.go) y los constructores de servicio y almacenamiento inicializan `defaultPairs` y comprobar la precedencia de las opciones de la operación.

### 2026-12-18 · F2.4 · Opciones predeterminadas por operación

**Completada** en `maintenance/api-audit` sobre `2eea3c2`. Antes del cambio, [TestDefaultStorageClassRequest](services/s3/defaults_test.go) reprodujo el defecto de la sección 4.4. La solicitud PUT que preparó el SDK de S3 carecía de la cabecera `X-Amz-Storage-Class` aunque la fábrica había recibido `STANDARD_IA`. La misma prueba verifica ahora el valor de la cabecera y su sustitución explícita en una segunda escritura.

El [generador](definitions/gen_service.go) y los [metadatos](definitions/metadata.go) conectan los grupos `DefaultServicePairs` y `DefaultStoragePairs` con los constructores. Hay funciones `WithDefaultServicePairs` y `WithDefaultStoragePairs` en el paquete `pairs` y en los proveedores. Las dos opciones también se aceptan mediante mapas con sus tipos Go. Las fábricas copian las listas y los valores binarios, incluidas las claves de cifrado. Los callbacks conservan su identidad.

Se adoptó la [precedencia por operación](docs/README/ARCHITECTURE.md#44-default-pairs). Para cada clave prevalece el primer par explícito de la llamada, después el valor específico de la operación y finalmente la opción general `default_*` que corresponda según los metadatos. Los grupos de servicio y almacenamiento son independientes. La validación de las opciones internas se hace al invocar la operación, siguiendo el [RFC 22](docs/rfcs/22-add-default-set-for-operations.md). Los métodos locales sin resultado de error conservan su comportamiento anterior.

Se corrigió la transferencia de opciones a las solicitudes de escritura en los adaptadores que omitían el tipo de contenido, la clase de almacenamiento de Kodo y la función de seguimiento de escritura de OneDrive. En S3 se añadió `default_server_side_encryption` para las operaciones que declaran ese parámetro. Las pruebas locales verificaron solicitudes de lectura, escritura y borrado, firmas, cifrado y aislamiento concurrente. Véanse los [resultados y las limitaciones](ENTORNO-PRUEBAS.md#2026-12-18--f24--pruebas-de-opciones-predeterminadas).

**Siguiente paso.** Retomar F2.5 en [el generador de iteradores](definitions/gen_iterator.go), [sus pruebas](types/iterator_test.go) y los proveedores que declaran `continuation_token`. Verificar qué listados pueden reanudarse y documentar el contrato de los demás.

### 2026-12-18 · F2.5 · Iteradores y reanudación de listados

**Completada** en `maintenance/api-audit` sobre `9880b25`. La [prueba de límites de página](types/iterator_test.go) reprodujo un riesgo de pérdida de datos. Tras entregar el primer objeto de una página con dos elementos, el iterador ya ofrecía el token de la página siguiente. Al reanudar desde ese token se omitía el segundo objeto.

El [contrato de reanudación](docs/README/ARCHITECTURE.md#72-continuable-interface) establece que un token no vacío permite continuar después del último objeto entregado. La cadena vacía indica que en esa posición no hay un token utilizable. El fin del listado se reconoce mediante `errors.Is(err, types.IterateDone)`. Los [cuatro iteradores generados](definitions/gen_iterator.go) admiten estados nulos, incluidos punteros nulos dentro de una interfaz, y conservan los datos de la última página. Se mantiene el límite de 100 páginas vacías consecutivas. Recorrer páginas con datos en busca de una ruta guardada cuenta como avance.

- FS, HDFS y USS en modo prefijo buscan la última ruta entregada. FTP guarda en decimal el número de entradas ya entregadas. Estos mecanismos requieren que el contenido y el orden permanezcan estables. Una ruta ausente o una posición inválida de FTP producen un error compatible con `types.ErrInvalidContinuationToken`.
- OneDrive y USS en modo directorio ofrecen el marcador siguiente al consumir la página completa. OneDrive sigue el enlace de continuación incluso en páginas cortas o vacías. USS conserva por separado la posición de cada directorio durante el recorrido recursivo.
- Los demás proveedores devuelven una cadena vacía. En S3 se corrigió el avance interno de los listados truncados y el uso de los marcadores siguientes en las cargas multiparte. La ampliación del soporte público sigue en F6.4.

Conviene reiniciar los listados que guardaron tokens de la implementación anterior. Se corrigió también la preparación aleatoria de la prueba de listados que fallaba de forma intermitente desde F2.2. Véanse los [resultados y las limitaciones](ENTORNO-PRUEBAS.md#2026-12-18--f25--pruebas-de-iteradores-y-reanudación).

**Siguiente paso.** En F2.6, normalizar los errores de `NewServicer` en los proveedores sin operaciones de servicio y verificar las correcciones previas de `Features()` y de los cinco constructores de la sección 5.1.

### 2026-12-18 · F4.7 · Directorios y escrituras de FTP

Se adelantó esta etapa tras reproducir los fallos de la sección 6.4 del entorno de pruebas. Se alinearon la firma de `createDir`, los metadatos y el despacho generado. `Features().CreateDir` está habilitado. Se comprobó la creación repetida, la consulta de directorios vacíos, el borrado mediante `RMD` y la conservación de un directorio con archivos. Las escrituras crean los padres necesarios y devuelven el número de bytes leídos de la fuente dentro del límite solicitado.

La matriz refleja el nuevo despacho de `CreateDir`. La apertura de FTP sigue marcada como pendiente en la sonda sin servidores. Se probó por separado con vsftpd en la [integración de FTP](ENTORNO-PRUEBAS.md#2026-12-18--f47--directorios-y-escrituras-de-ftp).

### 2026-12-18 · F2.6 · Capacidades de los constructores

**Completada** en `maintenance/api-audit`. La sonda reprodujo el éxito aparente de `services.NewServicer("fs")`. El [generador](definitions/gen_service.go) devuelve ahora una interfaz nula y un `services.InitError` compatible con `types.ErrNotImplemented` cuando los metadatos no habilitan ninguna operación de servicio. El error identifica el proveedor y la operación. Quienes solo necesiten acceder a objetos pueden llamar directamente a `NewStorager`.

La [sonda de constructores](internal/cmd/audit/probe.go.tmpl) verifica el contrato con pares, mapas y cadenas. En la [matriz](docs/README/API-MATRIX.csv) hay 10 proveedores con operaciones de servicio y 17 sin ellas. Cambiaron 68 filas de servicio. En estas últimas, la bandera de la instancia queda sin medición porque el cliente no se crea. Se mantuvieron las operaciones de almacenamiento.

Se comprobaron las características de Azure Blob, BOS y OneDrive frente a los metadatos y las de FTP con servidor simulado y vsftpd. CephFS, OCIOS, US3, WebDAV y ZIP siguen devolviendo un error controlado de almacenamiento sin instancia. Los resultados se detallan en la [bitácora](ENTORNO-PRUEBAS.md#2026-12-18--f26--constructores-e-integración).

### 2026-12-18 · F3.5 · Rangos, recursos y opciones de las operaciones

**Completada** sobre `b96da2d`. Antes de los cambios, al pedir dos bytes desde el desplazamiento 2 de `abcdef`, OneDrive devolvió `cdef` sin ejecutar el callback y USS devolvió `abcdef` al destino y al callback. Las [pruebas de OneDrive](services/onedrive/read_test.go) y [USS](services/uss/read_test.go) verifican ahora que ambos reciben `cd`.

Los dos clientes envían `Range`. La [copia de la respuesta](pkg/iowrap/http.go) comprueba el inicio de una respuesta parcial y descarta el prefijo de forma incremental si el servidor entrega el objeto completo. Se limita la salida y se cierra el cuerpo sin ocultar un error previo. USS asocia el contexto de la operación a cada solicitud. En ambos clientes se comprueba el modo de directorio solicitado al consultar metadatos.

OneDrive completa cada fragmento antes de subirlo y cancela la sesión si la entrada termina prematuramente. Las escrituras vacías usan una petición directa. Se rechazan el MD5 de archivo completo en OneDrive y la descripción en escrituras vacías antes de iniciar la solicitud. USS envía el MD5 y el tipo de contenido suministrados, limita la fuente y comprueba la cantidad de bytes leídos. Se corrigieron los ejemplos de credenciales y la ficha de USS, que anunciaba cuatro operaciones multipart deshabilitadas. Su implementación sigue en F4.9.

#### Revisión de los demás adaptadores

Se revisaron las 277 filas con despacho `delegate` de la [matriz](docs/README/API-MATRIX.csv). Se compararon los campos `HasX` de cada estructura generada de opciones con las referencias a `X` o `HasX` de las funciones que reciben ese tipo en el módulo, excluidos los archivos generados y las pruebas. También se buscaron referencias directas a `ctx` en las operaciones con ese argumento y se revisaron los cierres de los lectores.

El análisis sintáctico señaló 42 operaciones con al menos una opción sin referencia directa y 93 sin uso directo de `ctx`. Estas cifras incluyen candidatos que requieren interpretación. Por ejemplo, [S3](services/s3/storage.go#L509) y [QingStor](services/qingstor/storage.go#L536) vuelven a analizar los pares al firmar. Algunas operaciones son locales y algunos constructores siguen sin implementar. Los resultados de inspección siguientes quedan pendientes de corrección y de pruebas específicas.

| Área | Evidencia de código | Consecuencia y comprobación pendiente |
|---|---|---|
| Opciones de escritura | [FTP](services/ftp/storage.go#L167), [HDFS](services/hdfs/storage.go#L168) e [IPFS](services/ipfs/storage.go#L204) aceptan `ContentMd5` y `ContentType` sin usarlos en la escritura. [MinIO](services/minio/storage.go#L176) usa el tipo de contenido pero omite el MD5. | Verificar la solicitud, el almacenamiento de metadatos y el rechazo de opciones que el destino no admita. |
| Opciones de servicio | [S3](services/s3/service.go#L46) acepta `Location` en `Delete` y `Get` pero utiliza el cliente o la fábrica original. | Verificar con regiones distintas y decidir si se aplica o se rechaza la opción. |
| Recursos | Las lecturas de [BOS](services/bos/storage.go#L201), [Dropbox](services/dropbox/storage.go#L232), [Google Drive](services/gdrive/storage.go#L260) e [IPFS](services/ipfs/storage.go#L159) copian un lector sin cerrarlo explícitamente. | Medir el cierre cuando el escritor falla antes de llegar al final. La inspección por sí sola no cuantifica fugas. |
| Cancelación | [BOS](services/bos/storage.go#L201), [Dropbox](services/dropbox/storage.go#L232) y [FTP](services/ftp/storage.go) no trasladan el contexto de lectura al cliente subyacente. | Probar la cancelación durante una transferencia bloqueada. |
| Propagación de errores | [Azure Blob](services/azblob/storage.go#L253), [Azure Files](services/azfile/storage.go#L215), [GCS](services/gcs/storage.go#L198), [Kodo](services/kodo/storage.go#L238) y [MinIO](services/minio/storage.go#L126) pueden sustituir el error de lectura por el de cierre. [COS](services/cos/storage.go#L392), [OSS](services/oss/storage.go#L479), [QingStor](services/qingstor/storage.go), [S3](services/s3/storage.go#L587) y [Storj](services/storj/storage.go) descartan el resultado de `Close` en la lectura. | Inyectar por separado errores de copia, de cierre y simultáneos para verificar cuál recibe el llamador. |

Véanse los [resultados y límites de F3.5](ENTORNO-PRUEBAS.md#2026-12-18--f35--onedrive-y-uss). La siguiente etapa del plan es F4.1 para S3, con MinIO como servidor de referencia local.

### 2026-12-18 · F4.1 · S3

**Completada** en `maintenance/api-audit` sobre `96367f1`. Se reprodujeron el rechazo de `Copy`, la pérdida de clase y tipo de contenido en la inicialización multipart y la omisión de la región de `Get`. La [matriz](docs/README/API-MATRIX.csv) cambió únicamente en la fila de copia de S3.

- [Copy](services/s3/storage.go) utiliza una solicitud `CopyObject` en el mismo bucket. Escapa el origen una vez y conserva el prefijo de trabajo para las rutas relativas. Las pruebas cubren sobrescritura, directorios virtuales, caracteres especiales, origen ausente, cancelación y conservación del contenido y su tipo. Quedan fuera las copias recursivas y las que requieren dividir el objeto en partes.
- Los [metadatos](services/s3/internal/cmd/meta.go) activan la clase y el cifrado predeterminados de la copia, además de la clase y el tipo de contenido al iniciar una carga multipart. La región de la fábrica se aplica también al servicio. `Create`, `Delete` y `Get` admiten cambiarla por operación sin modificar el cliente compartido.
- [List y ListMultipart](services/s3/iterator.go) aceptan `WithContinuationToken` al terminar una página con más resultados. El listado de cargas conserva tanto la clave como el identificador. Se corrigió también el listado de directorio con ruta vacía, que podía ignorar el directorio de trabajo. Los listados de buckets siguen sin reanudación.
- **F6.2 sigue abierta.** El módulo `service/s3` del SDK v1.55.2 ofrece `PresignDeleteObject`. La [prueba compartida](tests/storage_http_signer.go) también exige que la eliminación con identificador multipart cancele esa carga. El SDK fijado carece de métodos específicos para firmar `AbortMultipartUpload`, `CreateMultipartUpload`, `ListParts` y `CompleteMultipartUpload`. Se mantienen deshabilitadas las cuatro operaciones públicas pendientes. La firma de subida de una parte ya está habilitada y se comprobó en MinIO.

Véanse los [resultados y límites de F4.1](ENTORNO-PRUEBAS.md#2026-12-18--f41--s3). La etapa siguiente es F4.2 para OBS.

### 2026-12-18 · F4.2 · OBS

**Completada** en `maintenance/api-audit` sobre `22e340b`. Las pruebas iniciales reprodujeron `ErrNotImplemented` en la lectura pública. También mostraron que `Stat` hacía un GET y dejaba el cuerpo abierto. La [matriz](docs/README/API-MATRIX.csv) registra cinco operaciones habilitadas en [los metadatos de OBS](services/obs/internal/cmd/meta.go) y en el adaptador regenerado.

- [Read](services/obs/storage.go) envía el rango explícito porque el SDK v3.23.9 omite la cabecera cuando el extremo final coincide con el inicial o queda abierto. La [rutina común](pkg/iowrap/http.go) comprueba la posición en respuestas parciales, descarta el prefijo si el servidor devuelve todo el objeto y cierra el cuerpo incluso si falla el destino. `Stat` usa HEAD para objetos publicados.
- `CreateMultipart`, `WriteMultipart`, `ListMultipart` y `CompleteMultipart` cubren la carga por partes. El adaptador convierte los índices a partir de cero en números de parte a partir de uno. Solo cambia el modo del objeto tras completar la carga con éxito. `ListModePart` enumera las cargas pendientes y conserva ambos marcadores de paginación. Los marcadores son internos.
- `Create`, `Stat` y `Delete` aceptan `WithMultipartID` para reconstruir, consultar o cancelar una carga. Repetir una cancelación que devuelve `NoSuchUpload` se considera éxito. Las pruebas verificaron que la cancelación conserva un objeto publicado con la misma clave.
- La suite compartida detectó además que las rutas absolutas duplicaban el directorio de trabajo y que las escrituras vacías omitían la longitud. Se corrigieron ambos problemas y se repitieron las pruebas en MinIO.

Véanse los [resultados y límites de F4.2](ENTORNO-PRUEBAS.md#2026-12-18--f42--obs). La etapa siguiente es F4.3 para Azure Blob.

### 2026-12-18 · F4.3 · Azure Blob

**Completada** en `maintenance/api-audit` sobre `48982e5`. La [matriz](docs/README/API-MATRIX.csv) registra cinco operaciones habilitadas en [los metadatos de Azure Blob](services/azblob/internal/cmd/meta.go) y en el adaptador regenerado: `Copy`, `CreateMultipart`, `WriteMultipart`, `ListMultipart` y `CompleteMultipart`.

- [Copy](services/azblob/storage.go) inicia la copia con `StartCopyFromURL` dentro del mismo contenedor. Después consulta el estado con esperas de 100 ms a 2 s hasta obtener `success`. El contrato de `Storager.Copy` es síncrono y Azure puede devolver la copia en estado `pending`. Si otra copia sustituye a la iniciada, se devuelve un error. La cancelación del contexto interrumpe la espera, pero no aborta la copia en el servidor. Se admite `WithAccessTier`.
- Azure asocia los bloques a un blob y no a un identificador de carga. Por eso [cada sesión multipart](services/azblob/multipart.go) usa un blob de bloques temporal en la raíz del contenedor: `.go-storage-multipart-v1/<clave en base64url>.<UUID>`. Así, dos cargas sobre la misma clave quedan aisladas y la cancelación conserva el objeto publicado. `CompleteMultipart` confirma la lista de bloques en el blob temporal con `If-Match`. Después lo copia al destino con la misma espera de `Copy` y lo elimina. Si la confirmación o la copia fallan, la sesión sigue disponible para reintentarla. Si la limpieza falla después de publicar, la operación devuelve un error con el objeto ya en `ModeRead`.
- `Part.ETag` contiene el identificador del bloque. Ese identificador incluye el UUID de la sesión y el índice. Volver a escribir un índice reemplaza la parte. Se rechazan las partes duplicadas o ajenas a la carga. `ListMultipart` toma la versión más reciente de cada bloque, confirmado o no. `ListModePart` enumera las sesiones pendientes. Los listados normales ocultan el prefijo temporal.
- `Create`, `Stat` y `Delete` aceptan `WithMultipartID`. Repetir una cancelación se considera éxito. Los metadatos informan 50 000 partes, de cero bytes a 2 147 483 647 bytes cada una. El SDK v0.14.0 decodifica los tamaños de los bloques como enteros de 32 bits con signo, aunque Azure admite bloques de 4000 MiB.
- Se corrigieron también tres problemas comunes. Las rutas absolutas ya no duplican el directorio de trabajo, como en S3 y OBS. El listado de directorio con ruta vacía ya no añade una barra al prefijo. `formatError` envuelve el error original con `%w`.

**Límites conocidos.** La credencial necesita permisos de escritura y borrado en la raíz del contenedor, aunque se configure un directorio de trabajo. Las sesiones abandonadas permanecen hasta su cancelación. Azure elimina los bloques sin confirmar a los siete días, pero el blob temporal vacío permanece. La ficha propone una regla de ciclo de vida para el prefijo. Mientras se completa una carga, los datos ocupan el doble de espacio. Con el prefijo temporal, el UUID y la codificación base64url, una clave multipart admite hasta 721 bytes en UTF-8 dentro del límite de 1024 caracteres de Azure. `Copy` y multipart no aceptan claves de cifrado del cliente ni ámbitos de cifrado.

**Block y Page siguen en F6.1.** El blob temporal usa internamente el ciclo de bloques, pero las operaciones públicas `CreateBlock`, `WriteBlock`, `CombineBlock`, `ListBlock`, `CreatePage` y `WritePage` siguen deshabilitadas. La [ficha de Azure Blob](docs/README/services/azblob.md) corrige además los ejemplos de clase de acceso y cifrado, que citaban funciones inexistentes.

Véanse los [resultados y límites de F4.3](ENTORNO-PRUEBAS.md#2026-12-18--f43--azure-blob). La etapa siguiente es F4.4 para GCS.

### 2026-12-18 · F4.4 · GCS

**Completada** en `maintenance/api-audit` sobre `6c03304`. La [matriz](docs/README/API-MATRIX.csv) registra cinco operaciones habilitadas en [los metadatos de GCS](services/gcs/internal/cmd/meta.go) y en el adaptador regenerado: `Copy`, `CreateMultipart`, `WriteMultipart`, `ListMultipart` y `CompleteMultipart`.

- [Copy](services/gcs/storage.go) usa `CopierFrom(...).Run`. El SDK v1.29.0 repite la llamada `rewrite` hasta que el servicio informa que terminó, por lo que la operación es síncrona. La cancelación del contexto detiene la copia antes de escribir el destino. No se admiten pares en la copia.
- **Evaluación del ciclo multipart.** El SDK fijado no ofrece la API multipart XML de GCS. La operación más cercana es Compose, que concatena hasta 32 objetos del mismo bucket en una sola petición. Se adoptó el diseño de F4.3: [cada sesión](services/gcs/multipart.go) tiene un objeto marcador en `.go-storage-multipart-v1/<clave en base64url>.<UUID>` y cada parte es un objeto debajo de él, con un índice de cinco dígitos. `CompleteMultipart` compone las partes en el destino y fija la generación de cada fuente. Si hay más de 32 partes, construye un árbol de objetos intermedios. El destino solo cambia con la última petición. Después elimina las partes, los intermedios y, al final, el marcador.
- `Part.ETag` contiene la generación del objeto de la parte. Antes de componer, se comparan las partes recibidas con un listado actual. Así se rechazan, con `ErrRestrictionDissatisfied`, las partes duplicadas, las ajenas a la carga y las reemplazadas después de escribirlas. El rechazo no depende de que el servidor respete la generación de las fuentes. Los metadatos informan 10 000 partes de cero bytes a 5 TiB.
- `Create`, `Stat` y `Delete` aceptan `WithMultipartID`. Repetir una cancelación se considera éxito. `ListModePart` enumera las sesiones pendientes y los listados normales ocultan el prefijo temporal.
- **Defectos corregidos durante la tarea.**
  - Cada página del listado creaba un iterador nuevo del SDK. Un directorio con más de 200 objetos devolvía siempre los mismos 200. El estado de página conserva ahora el iterador.
  - `Write` enviaba el texto base64 de `WithContentMd5` como si fueran los bytes del resumen, por lo que GCS real rechazaba toda escritura con MD5. Ahora se decodifica y se valida.
  - Una fuente más corta que `size` publicaba un objeto truncado. Ahora la escritura se cancela antes de cerrar el `Writer`.
  - Las rutas absolutas duplicaban el directorio de trabajo, y el listado de directorio con ruta vacía añadía una barra al prefijo. Se corrigieron como en S3, OBS y Azure Blob.
- El generador, a través de `templateutils`, termina con `not handled type` si un archivo del paquete declara un parámetro de tipo función. La auditoría, por su parte, solo reconoce implementaciones en `storage.go`. Por eso las operaciones multipart están en `storage.go` y las rutinas auxiliares no reciben funciones.

**Límites conocidos.** La credencial necesita permisos para crear, listar y borrar en la raíz del bucket, aunque se configure un directorio de trabajo. Las sesiones abandonadas permanecen hasta su cancelación. La ficha propone una regla de ciclo de vida para el prefijo. Las partes usan la clase predeterminada del bucket y el objeto compuesto conserva esa clase. En Nearline, Coldline y Archive, borrar las partes puede generar cargos por eliminación anticipada. Con eliminación temporal o control de versiones, las partes borradas pueden seguir facturándose. El objeto compuesto tiene CRC32C, pero no MD5. Multipart y `Copy` no admiten claves de cifrado del cliente. Una clave multipart admite hasta 714 bytes en UTF-8.

**Pendiente.** Los listados siguen sin `WithContinuationToken`, y el token devuelto es vacío según el contrato de F2.5. La [ficha de GCS](docs/README/services/gcs.md) corrige además el ejemplo de cifrado, que citaba funciones inexistentes.

Véanse los [resultados y límites de F4.4](ENTORNO-PRUEBAS.md#2026-12-18--f44--gcs). La etapa siguiente es F4.5 para MinIO.

### 2026-12-19 · F4.5 · MinIO

**Completada** en `maintenance/api-audit` sobre `85fbb99`. La [matriz](docs/README/API-MATRIX.csv) registra cuatro operaciones habilitadas en [los metadatos de MinIO](services/minio/internal/cmd/meta.go) y en el adaptador regenerado: `CreateMultipart`, `WriteMultipart`, `ListMultipart` y `CompleteMultipart`. `Copy` ya estaba habilitada.

- El ciclo multipart usa directamente la API S3 a través de `minio.Core` del SDK v7.0.70. Se siguió el modelo de F4.2: [el adaptador](services/minio/storage.go) convierte los índices a partir de cero en números de parte a partir de uno y ordena las partes sin modificar el slice del llamador. Solo cambia el modo del objeto tras completar la carga con éxito. `ListMultipart` y `ListModePart` paginan con los marcadores de S3 y detectan la falta de avance.
- `Create`, `Stat` y `Delete` aceptan `WithMultipartID`. Repetir una cancelación que devuelve `NoSuchUpload` se considera éxito y `formatError` asigna ese código a `ErrObjectNotExist`. `CreateMultipart` acepta el tipo de contenido y la clase de almacenamiento. Cada parte acepta MD5 y callback de progreso. Los metadatos informan 10 000 partes de 5 MiB a 5 GiB.
- **Verificación de las operaciones compatibles con S3.** Pasaron las suites compartidas `Storager`, `Copier` y `Multiparter`, además de la lectura por rangos a ambos lados de la unión de dos partes. Sigue omitida `TestListEmptyDir`, porque MinIO no declara `CreateDir`.
- **Defectos corregidos durante la tarea.**
  - `Write` aceptaba `WithContentMd5` sin enviarlo. Ahora se valida y se envía en una única solicitud `PutObject`, y el servidor rechaza el contenido que no coincide.
  - El error de cierre de la lectura reemplazaba el error de copia. Ahora solo se informa si la copia terminó bien.
  - `getAbsPath` trataba como absoluta solo una ruta que empezara por el directorio de trabajo. Ahora sigue la convención de los demás adaptadores: una barra inicial selecciona la raíz del bucket. El listado de directorio con ruta vacía ya no añade una barra al prefijo.
  - La prueba de integración configuraba el directorio de trabajo sin barra final y no se detenía si fallaba la construcción.

**Límites conocidos.** Una escritura con MD5 y `Copy` usan una sola solicitud, limitada a 5 GiB. Las partes intermedias menores de 5 MiB se rechazan al completar la carga, no al escribirlas. MinIO RELEASE.2025-10-15 lista las cargas pendientes solo con la clave exacta del objeto. Con un prefijo más corto devuelve una lista vacía, aunque Amazon S3 lo admite.

**Pendiente.** `CreateDir` sigue sin implementarse en MinIO. Las clases de almacenamiento requieren un despliegue con codificación de borrado. La comprobación en otros servidores se solicita en la [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

Véanse los [resultados y límites de F4.5](ENTORNO-PRUEBAS.md#2026-12-19--f45--minio). La etapa siguiente es F4.6 para COS.

### 2026-12-19 · F4.6 · COS

**Completada** en `maintenance/api-audit` sobre `61ce32e`. La [matriz](docs/README/API-MATRIX.csv) registra cuatro operaciones habilitadas en [los metadatos de COS](services/cos/internal/cmd/meta.go) y en el adaptador regenerado: `Copy`, `CreateAppend`, `WriteAppend` y `CommitAppend`.

- [Copy](services/cos/storage.go) usa `PUT Object - Copy` del SDK v0.7.50 dentro del mismo bucket y sobrescribe el destino. El SDK detecta los errores incrustados en una respuesta 200. Una clave de origen con `?` se rechaza con `ErrRestrictionDissatisfied` antes de enviar la solicitud, porque el SDK interpreta lo que sigue como identificador de versión.
- **Append.** COS no puede añadir datos a un objeto normal. `CreateAppend` elimina el objeto existente, como OSS, pero no crea el nuevo. La primera escritura no vacía crea el objeto adjuntable con el tipo de contenido indicado. Cada escritura envía el desplazamiento como `position`, de modo que COS rechaza una posición obsoleta, y adopta la posición siguiente que devuelve el servidor. Una escritura de cero bytes no envía nada. Si no se añadió nada, `CommitAppend` guarda un objeto vacío. Este diseño no depende de que COS acepte un cuerpo vacío en `APPEND Object`, comportamiento que no se pudo confirmar en la documentación. Los metadatos informan 5 GB por adición y en total.
- **Defectos corregidos durante la tarea.**
  - `formatError` solo reconocía los errores de go-storage sin envolver. Un error de límite con contexto, como los de `Write` y `WriteMultipart`, llegaba como `ErrUnexpected`. Ahora se usa `errors.As`.
  - La lectura descartaba el resultado de `Close`. Ahora lo informa si la copia terminó bien.
  - `getAbsPath` adopta la convención de los demás adaptadores: una barra inicial selecciona la raíz del bucket. El listado de directorio con ruta vacía ya no envía el prefijo `/` en la raíz ni duplica la barra con un directorio de trabajo.

**Límites conocidos.** `Copy` usa una sola solicitud, limitada a 5 GB, y COS no copia objetos adjuntables. Los objetos adjuntables no participan en el versionado ni en las reglas de ciclo de vida, y los buckets con varias zonas de disponibilidad no admiten `APPEND Object`. El objeto adjuntable no existe hasta la primera escritura no vacía o hasta `CommitAppend`.

**Pendiente.** No hay emulador local de COS. Las pruebas usaron un servidor HTTP en memoria que reproduce el flujo de solicitudes, no el comportamiento del proveedor. La comprobación con una cuenta real se solicita en la [guía de contribución](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

Véanse los [resultados y límites de F4.6](ENTORNO-PRUEBAS.md#2026-12-19--f46--cos). La etapa siguiente es F4.8 para Dropbox y Google Drive.

### 2026-12-19 · F4.8 · Dropbox y Google Drive

**Completada** en `maintenance/api-audit` sobre `4cbda68`. La [matriz](docs/README/API-MATRIX.csv) confirma que `Copy` y `Move` en Dropbox y `Move` en Google Drive pasaron de `ErrNotImplemented` a métodos habilitados en los metadatos, el código generado y las instancias. Ambas implementaciones operan sobre archivos y siguen el [contrato de reemplazo](docs/rfcs/134-write-behavior-consistency.md). Si las dos rutas corresponden al mismo identificador, la operación termina sin modificar el archivo.

- [Dropbox](services/dropbox/storage.go) usa `CopyV2` y `MoveV2` del SDK v6.0.5. Para reemplazar un archivo, mueve el destino anterior a un nombre temporal en la misma carpeta. Si la transferencia falla, intenta restaurarlo. Si tiene éxito, elimina el respaldo con la revisión devuelta por Dropbox. El [transporte HTTP](services/dropbox/utils.go) propaga el contexto de cada llamada y permite hasta 30 segundos para recuperar o limpiar el respaldo después de una cancelación.
- [Google Drive](services/gdrive/storage.go) usa `Files.Update` del SDK v0.183.0 para cambiar el nombre y, cuando corresponde, la carpeta del archivo. La copia existente eliminaba el destino antes de copiar y omitía la carpeta de destino. Ahora ambas operaciones resuelven las rutas por nombre y carpeta, descartan los elementos de la papelera, rechazan coincidencias múltiples y envían el destino anterior a la papelera solo después de la transferencia. Se invalidan las entradas afectadas de la caché. También se corrigieron el avance entre páginas y la gestión de errores de `Stat`.
- Ambas lecturas cierran el cuerpo de la respuesta. Los errores de cancelación y las causas de los errores de transferencia se conservan para `errors.Is` y `errors.As`.

**Límites.** Ninguno de los dos reemplazos es atómico. Si falla la recuperación o la limpieza en [Dropbox](docs/README/services/dropbox.md#copying-and-moving-files), el error indica la ruta temporal que conviene revisar. En [Drive](docs/README/services/gdrive.md#copying-and-moving-files), si falla el envío a la papelera, pueden quedar dos archivos con el mismo nombre. El error identifica el archivo anterior. La [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-19--f48--dropbox-y-google-drive) distingue la simulación HTTP de las integraciones pendientes con cuentas reales.

**Siguiente paso.** F4.9. Empezar por [los metadatos de BOS](services/bos/internal/cmd/meta.go) y [su adaptador](services/bos/storage.go). Contrastar el SDK con las suites [Multiparter](tests/multiparter.go) y [Appender](tests/appender.go). Continuar con Kodo y USS. La [ficha de USS](docs/README/services/uss.md) ya indica que `Multiparter` no está disponible.

### 2026-12-19 · F4.9 · BOS, Kodo y USS

**Completada con pruebas HTTP locales** en `maintenance/api-audit` sobre `ba1aa2e`. Se habilitaron `CreateMultipart`, `WriteMultipart`, `ListMultipart` y `CompleteMultipart` en los tres servicios, además de `CreateAppend`, `WriteAppend` y `CommitAppend` en BOS. Las 15 filas correspondientes de la [matriz](docs/README/API-MATRIX.csv) concuerdan con los metadatos, los métodos generados y las capacidades de las instancias.

Los tres adaptadores usan índices desde cero. Permiten recuperar una sesión con `Stat` y `WithMultipartID`, enumerar sus partes y cancelarla con `Delete` y el mismo identificador. La [prueba de dos partes](tests/multipart_roundtrip.go) reanuda la carga, confirma las partes entregadas en orden inverso, cancela otra sesión sobre la misma clave y compara cada byte del objeto publicado.

- [BOS](services/bos/storage.go) usa multipart nativo. `CreateAppend` reemplaza el objeto existente. Cada escritura posterior envía el desplazamiento esperado, incluido el cero, y se publica de inmediato. `CommitAppend` cambia el modo del objeto local. El detector de carreras reveló que el SDK v0.9.183 modifica el tiempo de espera de un cliente HTTP global. El adaptador [serializa las solicitudes](services/bos/utils.go) entre instancias. El contexto permite cancelar la espera, pero el SDK carece de cancelación durante el envío.
- [Kodo](services/kodo/storage.go) usa la API v2. El adaptador fija la longitud de la parte y corrige el nombre del parámetro de paginación que envía el SDK v7.21.1. La [consulta de partes](https://developer.qiniu.com/products/kodo/rs/multipartupload-interface/4-listparts) requiere el ID. Por ello, `ListModePart` solo devuelve sesiones creadas o reanudadas en esa instancia y verificadas con el proveedor. Para reanudar tras un reinicio hay que conservar la clave y el ID.
- [USS](services/uss/storage.go) guarda el manifiesto y las partes en `.go-storage-multipart-v1/` bajo el directorio de trabajo. Se reservan 8 MiB por parte salvo la última, que puede ser menor. Al confirmar se conoce la longitud total que requiere la [API de UPYUN](https://help.upyun.com/knowledge-base/rest_api/). El adaptador descarga y verifica cada parte y vuelve a enviarla. Una sola parte se publica con un PUT normal. Conviene usar un directorio privado y prever [costes de transferencia y almacenamiento temporal](docs/README/services/uss.md#multipart-uploads). Si falla la limpieza después de publicar, el error identifica la sesión.

La [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-19--f49--bos-kodo-y-uss) separa las pruebas locales de las integraciones pendientes. Se actualizaron los [llamados a voluntarios](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) para los tres proveedores.

**Siguiente paso.** F4.10. Contrastar las operaciones de `Servicer` en [Azure Files](services/azfile/internal/cmd/meta.go) y [Storj](services/storj/internal/cmd/meta.go) con sus implementaciones y revisar la viabilidad de `Appender` en Azure Files.

### 2026-12-19 · F4.10 · Azure Files y Storj

**Completada con pruebas locales** en `maintenance/api-audit`, sobre `ba1aa2e` y los cambios locales de F4.9. Al inicio, los dos constructores de `Servicer` devolvían `ErrNotImplemented`. Las fichas mostraban ejemplos con una función `New` inexistente y Azure Files anunciaba `Appender` con sus tres operaciones deshabilitadas.

- [Azure Files](services/azfile/service.go) administra recursos compartidos con `Create`, `Get`, `List` y `Delete`. Las consultas respetan la paginación y no crean directorios. Abrir directamente la raíz con `NewStorager` ya no intenta crearla. La eliminación afecta a todo el recurso compartido y no solicita borrar sus instantáneas.
- [Appender en Azure Files](services/azfile/storage.go) admite un escritor por archivo. `CreateAppend` reemplaza el contenido anterior. Cada escritura comprueba longitud y ETag, amplía el archivo y escribe un rango de hasta 4 MiB. Son solicitudes separadas y un lector puede observar ceros entre ambas. Ante un fallo de escritura se intenta restaurar la longitud solo si aún coinciden la versión y la longitud posteriores a la ampliación. `CommitAppend` vuelve a verificar el estado remoto. La [ficha](docs/README/services/azfile.md#appending-to-files) describe las limitaciones.
- [Storj](services/storj/service.go) administra buckets con las cuatro operaciones de `Servicer`. El servicio comparte el proyecto Uplink con las instancias que devuelve. `Delete` conserva los errores de bucket no vacío. Se corrigieron la [sintaxis del permiso de acceso](docs/README/services/storj.md#bucket-management) y el cierre del proyecto.
- La [integración con TestPlanet](services/storj/tests/testdata/planet_test.go) por TCP reveló cargas sin cerrar en [Write](services/storj/storage.go). El adaptador ahora valida el tamaño y el lector antes de iniciar la carga y la cancela si falla la copia. [TestInterruptedWrite](services/storj/tests/storage_test.go) confirmó que el objeto anterior sigue intacto cuando la fuente termina antes de tiempo.
- La [sonda](internal/cmd/audit/probe.go.tmpl) ya puede abrir ambos adaptadores sin consultar un servidor. Usa una credencial ficticia de Azure y un permiso sintético de Storj para un satélite inexistente en la interfaz local. Frente al estado de F4.9 cambiaron 72 filas de la [matriz](docs/README/API-MATRIX.csv). Se habilitaron 11 operaciones y se midieron también las capacidades que antes quedaban pendientes.

La [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-19--f410--azure-files-y-storj) distingue los resultados de las simulaciones y las pruebas de integración. Se actualizaron los [llamados a voluntarios](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

**Siguiente paso.** F5.1. Contrastar la clasificación de OCI Object Storage con [sus metadatos](services/ocios/internal/cmd/meta.go) y los constructores antes de implementar las operaciones de la sección 5.1.

### 2026-12-19 · F5.1 · OCI Object Storage

**Completada con pruebas locales** en `maintenance/api-audit`, sobre `e3fdd9e`. La clasificación estable de la revisión inicial aún aparecía en la [guía de arquitectura](docs/README/ARCHITECTURE.md). El [README](README.md) ya indicaba Stub. La configuración publicada fallaba al analizar la cadena y los constructores devolvían `ErrNotImplemented`. Las siete operaciones internas de almacenamiento habilitadas terminaban en `panic`.

- El [cliente HTTPS](services/ocios/client.go) usa la biblioteca estándar de Go y [firmas de solicitudes de OCI](https://docs.oracle.com/en-us/iaas/Content/API/Concepts/signingrequests.htm). La [configuración](services/ocios/config.go) lee el perfil `DEFAULT` con clave RSA sin cifrar. La región corresponde al dominio comercial de Oracle. El espacio de nombres se puede indicar o consultar al ejecutar la primera operación.
- El [servicio](services/ocios/service.go) crea, consulta, lista y elimina buckets. Crear y listar requieren el OCID explícito del compartimento. El [almacenamiento](services/ocios/storage.go) admite metadatos, lectura por rangos, escritura, eliminación y listados por prefijo o directorio. Una respuesta `NotAuthorizedOrNotFound` conserva el error de permisos al eliminar.
- Las [cargas multipart](services/ocios/multipart.go) permiten reanudar con la ruta y el ID, enumerar y confirmar partes o cancelar la carga. El cliente filtra por prefijo las sesiones que devuelve el listado del bucket.
- Se clasificó OCI como **Beta** en la [ficha](docs/README/services/ocios.md), el README y la guía de arquitectura. La [prueba local](ENTORNO-PRUEBAS.md#2026-12-19--f51--oci-object-storage) verifica solicitudes firmadas con claves temporales. Queda pendiente la [integración en una cuenta autorizada](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).
- La [auditoría](internal/cmd/audit/main.go) también inspecciona `multipart.go`. La [sonda](internal/cmd/audit/probe.go) genera su propio perfil temporal. En la [matriz](docs/README/API-MATRIX.csv) solo cambiaron las 36 filas de OCI. Hay 15 operaciones habilitadas con implementación y constructor funcional.

**Siguiente paso.** F5.2. Revisar [ZIP](services/zip/) y adaptar los casos de [TAR](services/tar/) para comprobar la apertura, el índice, las lecturas parciales y los metadatos de archivos locales en modo de solo lectura.

### 2026-12-20 · F5.2 · ZIP

**Completada con archivos locales** en `maintenance/api-audit`, sobre `9d58e2e` y la implementación de ZIP en curso. En una copia de esa revisión, `TestArchiveNameAndWorkDir` y `TestArchiveConnection` reprodujeron el error `not implemented` al abrir el archivo.

- El [constructor](services/zip/utils.go) abre el ZIP en modo de solo lectura e indexa el directorio central sin extraer los archivos. Acepta la ruta por nombre, por un endpoint `file:` o por cadena de conexión. El directorio de trabajo limita las rutas visibles. Se corrigió la aceptación de enlaces simbólicos con barra final y de componentes como `C:` que podían quedar al principio de una ruta relativa.
- [List, Stat y Metadata](services/zip/storage.go) distinguen las entradas explícitas de los directorios inferidos. El listado por prefijo conserva el orden del archivo. El listado por directorio devuelve cada hijo inmediato una sola vez. `Read` abre un lector independiente por llamada y comunica al callback los bytes entregados al destino. Para alcanzar un desplazamiento debe leer y descartar los bytes anteriores. Una lectura que termina antes del final no comprueba la integridad del miembro completo.
- La [sonda](internal/cmd/audit/probe.go) abre un ZIP temporal. En la [matriz](docs/README/API-MATRIX.csv) cambiaron únicamente las 32 filas de almacenamiento de ZIP. Las cuatro operaciones habilitadas coinciden con los metadatos, el despacho generado y la [ficha del adaptador](docs/README/services/zip.md). ZIP queda en **Beta**. Las operaciones de escritura y de servicio siguen deshabilitadas.
- Las [pruebas locales](ENTORNO-PRUEBAS.md#2026-12-20--f52--zip) incluyeron archivos ZIP64, lecturas concurrentes y comparación con Info-ZIP. En [Help wanted](docs/README/CONTRIBUTING.md#local-zip-checks) se solicitan comprobaciones con otras herramientas de creación de archivos ZIP. No se requiere una cuenta externa.

### 2026-12-20 · Sondas de FTP, HDFS e IPFS

La [sonda de constructores](internal/cmd/audit/probe.go.tmpl) devolvía `pending` para los tres adaptadores incluso con sus servidores disponibles y las integraciones activadas. Se reprodujeron las tres omisiones y se corrigió [TestConstructors](internal/cmd/audit/probe_test.go) para que pueda comprobar la inicialización, las opciones predeterminadas y las capacidades de cada instancia con la configuración de su módulo.

Con los tres servidores activos pasaron las 221 pruebas y subpruebas de la raíz sin omisiones. Además, pasaron las 88 pruebas y subpruebas de [integración en el laboratorio](ENTORNO-PRUEBAS.md#2026-12-20--sondas-de-ftp-hdfs-e-ipfs). La matriz sin conexión se reprodujo sin cambios.

**Siguiente paso.** F5.3. El servidor de rclone ya respondió a las operaciones de WebDAV por HTTP. Revisar [los metadatos](services/webdav/internal/cmd/meta.go) y [el constructor](services/webdav/utils.go), reproducir el fallo de apertura desde Go y comprobar las operaciones de la sección 5.1 contra [el servidor de rclone](ENTORNO-PRUEBAS.md#67-webdav-mediante-rclone).

### 2026-12-20 · F5.3 · WebDAV

**Completada contra rclone 1.70.3** en `maintenance/api-audit`, sobre `1de6de6`. Se reprodujo el rechazo de la cadena de conexión documentada. La [fábrica](services/webdav/utils.go) acepta un endpoint HTTP o HTTPS con ruta base, autenticación Basic y un directorio de trabajo. Valida la configuración localmente y se autentica al ejecutar las operaciones.

- La [implementación](services/webdav/storage.go) habilita las siete operaciones de almacenamiento, `CreateDir`, `Copy` y `Move`. `Create` construye una referencia local. `Write` prepara la longitud declarada antes del PUT para detectar lectores incompletos sin truncar el destino. Las entradas mayores de 8 MiB usan un archivo temporal. `Read` admite rangos incluso si el servidor responde con el archivo completo.
- [PROPFIND](services/webdav/properties.go) obtiene los metadatos y los hijos inmediatos de una colección. Se distingue entre propiedades opcionales ausentes y recursos inexistentes. Se rechazan las respuestas que identifican rutas ajenas a la consulta. El listado requiere una respuesta completa del servidor y carece de token de reanudación.
- Las copias y los movimientos se ejecutan en el servidor y se limitan a archivos. El adaptador comprueba el destino y rechaza el borrado del directorio de trabajo y de colecciones con hijos visibles. Las comprobaciones previas y las modificaciones son solicitudes independientes. No se adquieren bloqueos frente a cambios concurrentes.
- La [matriz](docs/README/API-MATRIX.csv) cambió en las 32 filas de almacenamiento de WebDAV. Las diez operaciones habilitadas coinciden con la [ficha](docs/README/services/webdav.md), los metadatos y la instancia. El módulo queda en **Beta**. Las [pruebas](ENTORNO-PRUEBAS.md#2026-12-20--f53--webdav) cubrieron HTTP local con rclone. En [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) se solicita contrastar el comportamiento en Nextcloud, ownCloud y Apache mod_dav con acceso autorizado.

**Siguiente paso.** F5.4. Contrastar [la ficha de US3](docs/README/services/us3.md) con [los metadatos](services/us3/internal/cmd/meta.go) y [los constructores](services/us3/utils.go). Preparar pruebas locales de autenticación, administración de buckets, operaciones de objetos, paginación y multipart.

### 2026-12-21 · F5.4 · US3

**Completada con simulación local y MinIO** en `maintenance/api-audit` sobre `c0722f4`. Se reprodujo el rechazo de la cadena documentada. La [fábrica](services/us3/internal/cmd/meta.go) solo admitía el directorio de trabajo. Ahora se pueden construir el servicio y el almacenamiento por pares, mapa o cadena de conexión.

- La [administración de buckets](services/us3/service.go) usa la [API de UCloud](https://www.ucloud-global.com/en/docs/api/ufile-api). Permite crear buckets privados, consultarlos y enumerarlos por región y proyecto, y eliminarlos. Se conservan los errores por falta de permisos, bucket no vacío y restricción temporal de borrado.
- El [cliente](services/us3/client.go) convierte el dominio regional publicado al dominio compatible con S3. Las [operaciones de objetos](services/us3/storage.go) usan el SDK de AWS para Go con firma v4. Admiten lectura por rangos, metadatos, escritura de hasta 1 GiB y listados por prefijo o directorio. El adaptador prepara la longitud declarada antes de enviar la escritura y utiliza un archivo temporal si supera 8 MiB.
- Las [cargas multipart](services/us3/multipart.go) usan partes de 8 MiB salvo la última, según las [restricciones de US3](https://www.ucloud-global.com/en/docs/ufile/devguide/s3/s3_introduction). Se pueden enumerar las cargas, recuperar una sesión por clave e ID, listar las partes, confirmar o cancelar. Los listados avanzan entre páginas sin exponer un token de reanudación.
- En la [matriz](docs/README/API-MATRIX.csv) cambiaron únicamente las 36 filas de US3. Las 15 operaciones habilitadas coinciden con la [ficha](docs/README/services/us3.md), los metadatos y las capacidades de las instancias. US3 queda en **Beta**. La [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-21--f54--us3) distingue las simulaciones de las pruebas contra MinIO. Se solicitan [comprobaciones en cuentas autorizadas](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

**Siguiente paso.** F5.5. Contrastar [el constructor de CephFS](services/cephfs/utils.go) con [la ficha](docs/README/services/cephfs.md) y revisar las dependencias disponibles antes de elegir entre un cliente nativo y un montaje. Verificar los requisitos del [entorno de integración aislado](ENTORNO-PRUEBAS.md#68-cephfs-mediante-microceph-en-una-máquina-virtual).

### 2026-12-21 · F5.5 · CephFS

**Completada con MicroCeph** en `maintenance/api-audit` sobre `de6d77d`. La prueba inicial de [apertura del montaje](services/cephfs/tests/storage_test.go) devolvió `types.ErrNotImplemented` con el volumen disponible. El [constructor](services/cephfs/utils.go) ahora abre un directorio existente y [verifica su sistema de archivos](services/cephfs/mount_linux.go) mediante el descriptor abierto. Si falta el montaje, rechaza el directorio local.

- **Configuración y autenticación.** La [ficha](docs/README/services/cephfs.md) sustituye la propuesta de conexión directa por un `work_dir` absoluto sobre el montaje del kernel de Linux. El anfitrión gestiona la identidad CephX y la conexión. Se rechazan los valores no vacíos de `endpoint` y `credential`. La aplicación debe cerrar el descriptor al terminar. Esta modalidad permite usar Go sin enlazar `libcephfs`. Quedan fuera del alcance el montaje por FUSE y la apertura de sesiones CephX desde el proceso.
- **Operaciones.** La [implementación](services/cephfs/storage.go) usa `os.Root` para limitar las rutas al directorio de trabajo. Habilita las siete operaciones básicas, directorios, enlaces simbólicos, copia, movimiento y el ciclo de anexado. Las escrituras y copias sustituyen el destino una vez completado el archivo temporal. El anexado admite un escritor por archivo y la confirmación ejecuta `Sync`. El listado carga los hijos inmediatos en memoria y admite reanudación por ruta mientras el directorio permanezca estable.
- **Verificación.** Pasaron las [pruebas locales y de integración](ENTORNO-PRUEBAS.md#2026-12-21--f55--cephfs) con el detector de carreras. Solo cambiaron las 32 filas de almacenamiento de CephFS en la [matriz](docs/README/API-MATRIX.csv). La sonda con el montaje activo confirmó las 14 operaciones habilitadas en los [metadatos](services/cephfs/internal/cmd/meta.go). CephFS queda en **Beta**. En [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) se solicitan pruebas de cuotas y relevo del servidor de metadatos con acceso autorizado.

**Siguiente paso.** F6.1. Preparar las suites de Block y Page en [tests](tests/) y contrastar el ciclo de bloques con el [SDK de Azure Blob](services/azblob/go.mod), la [implementación multipart](services/azblob/multipart.go) y los [metadatos](services/azblob/internal/cmd/meta.go). F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-22 · F6.1 · Bloques y páginas de Azure Blob

**Completada con Azurite** en `maintenance/api-audit` sobre `0c349d4`. Se retomaron la implementación y las pruebas locales en curso. Azure Blob es el primer proveedor que habilita las seis operaciones de la sección 6.1. La [ficha del servicio](docs/README/services/azblob.md#block-blobs) documenta sus opciones y límites.

- **Generación.** Al habilitar `CombineBlock` en el [adaptador de prueba](definitions/tests/main.go) con el generador anterior, la compilación falló porque `formatError` recibía `bids` de tipo `[]string` donde esperaba una cadena. El [generador](definitions/gen_service.go) comprueba ahora el tipo completo. [TestCombineBlockArguments](definitions/tests/storage_test.go) confirma que se preservan el orden y las repeticiones. Las suites compartidas usan un contexto compatible con Go 1.21, la versión declarada en el módulo raíz.
- **Bloques.** [TestBlocker](tests/blocker.go) comprueba la escritura, la sustitución, el listado y la publicación ordenada. [CreateBlock](services/azblob/block.go) abre una referencia local sin truncar el destino. Los bloques pendientes se comparten por clave. Si un identificador tiene dos versiones, el listado devuelve la pendiente, que es la que selecciona la publicación. Para aislar sesiones simultáneas se mantiene [multipart](services/azblob/multipart.go).
- **Páginas.** [TestPager](tests/pager.go) comprueba escrituras fuera de orden, sobrescritura y lectura a través de una zona sin escribir. [CreatePage](services/azblob/page.go) exige una capacidad y reemplaza el contenido previo. Para actualizar un blob existente se usa `Stat` y después `WritePage`. El adaptador comprueba la alineación a 512 bytes y los límites del intervalo antes de enviar los datos.
- **Verificación.** Pasaron las [pruebas con el detector de carreras](ENTORNO-PRUEBAS.md#2026-12-22--f61--bloques-y-páginas-de-azure-blob). En una copia temporal se regeneraron los 27 adaptadores y el ejemplo. Los resultados coincidieron con los archivos de trabajo tras normalizar el formato de OSS en la copia. El [comando de auditoría](internal/cmd/audit/main.go) reconoce ambos grupos y sus archivos. Solo cambiaron las seis filas esperadas de `azblob` en la [matriz](docs/README/API-MATRIX.csv). La validación en una cuenta de Azure queda en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

**Siguiente paso.** F6.2. Empezar por las cuatro firmas HTTP deshabilitadas en [S3](services/s3/storage.go) y contrastar sus [metadatos](services/s3/internal/cmd/meta.go) con las pruebas de [eliminación](tests/storage_http_signer.go) y [multipart](tests/multipart_http_signer.go). Verificar las solicitudes firmadas contra el MinIO local. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-22 · F6.2 · Firmas HTTP de eliminación y multipart

**Completada con verificación local** en `maintenance/api-audit` sobre `8a7a55d`. Al iniciar las pruebas, las cuatro operaciones pendientes de S3 y la iniciación multipart de OSS y QingStor devolvían `types.ErrNotImplemented`. Los tres adaptadores permiten ahora firmar el ciclo completo. [La eliminación](tests/storage_http_signer.go) con un identificador de carga cancela esa carga y conserva el objeto publicado. Se rechaza un identificador vacío para evitar una eliminación accidental.

- **S3.** El [adaptador](services/s3/storage.go) utiliza el serializador y el resolvedor de endpoints del SDK v1.55.2. Para las operaciones sin método específico de firma y las dos formas de eliminación, [el firmante](services/s3/internal/presign/multipart.go) sustituye la etapa de firma de Smithy y usa SigV4 del SDK sin enviar la solicitud. La subida de partes mantiene `PresignUploadPart`. Las [pruebas locales](services/s3/sign_test.go) cubren claves con caracteres especiales, cabeceras del propietario, valores predeterminados, reanudación, vigencia, cancelación y orden del XML. MinIO aceptó el [ciclo multipart firmado](tests/multipart_http_signer.go) y rechazó una eliminación caducada.
- **OSS y QingStor.** [OSS](services/oss/sign.go) usa `SignURL` del SDK v3.0.1. [QingStor](services/qingstor/sign.go) usa los constructores de solicitudes y `SignQuery` del SDK v4.4.0. Se ejecutaron las solicitudes contra un receptor HTTP local. La aceptación de las firmas y el rechazo por caducidad en los proveedores quedan en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access), junto con los casos específicos de AWS.
- **IPFS.** Se mantuvo `QuerySignHTTPRead` por compatibilidad. La [prueba del gateway](services/ipfs/tests/storage_test.go) confirmó que devuelve un [enlace público sin caducidad](docs/README/services/ipfs.md#public-gateway-reads). Se retiraron los dos métodos internos con `panic`. La escritura y la eliminación firmadas siguen deshabilitadas.
- **Verificación.** Los [resultados por módulo](ENTORNO-PRUEBAS.md#2026-12-22--f62--firmas-http-de-eliminación-y-multipart) suman 391 pruebas y subpruebas aprobadas, 13 omitidas y ningún fallo. El [comando de auditoría](internal/cmd/audit/main.go) incluye ahora `sign.go`. Cambiaron 16 filas en la [matriz](docs/README/API-MATRIX.csv), cuatro de S3, cinco de OSS, cinco de QingStor y dos de IPFS. La regeneración aplicó también `gofmt` al archivo generado de OSS, que conservaba el formato original del generador.

**Siguiente paso.** F6.3. Revisar el ejemplo de `Reach` en el [README](README.md) y las fichas de [S3](docs/README/services/s3.md) y [QingStor](docs/README/services/qingstor.md). Decidir cómo representar los enlaces públicos teniendo en cuenta el caso del gateway de IPFS. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-22 · F6.3 · Retirada de Reach de la documentación vigente

**Completada** en `maintenance/api-audit` sobre `3f333f1`. Se decidió mantener retirada la interfaz `Reacher`. La [propuesta de firma HTTP](docs/rfcs/706-support-http-signer.md#compatibility) anticipaba su retirada y el [historial de v4.7.0](docs/README/CHANGELOG.md#v470---2021-09-02) registra su deprecación. La [API actual](types/operation.generated.go) permite preparar solicitudes HTTP por operación. Publicar un objeto con acceso anónimo depende de la configuración del proveedor.

- **Documentación.** El [ejemplo de lectura](README.md#http-read-requests) comprueba `Features().QuerySignHTTPRead` y conserva la solicitud completa. Las fichas de [S3](docs/README/services/s3.md#signed-requests) y [QingStor](docs/README/services/qingstor.md#signed-requests) explican el acceso temporal. La excepción de [IPFS](docs/README/services/ipfs.md#public-gateway-reads) queda explícita en el ejemplo. Se conservaron los RFC y los registros históricos.
- **Regresión.** [TestDocumentedOperationGroups](internal/cmd/audit/probe_test.go) falló inicialmente en el README y en las dos fichas. Ahora verifica que las interfaces citadas en las aserciones de tipo del ejemplo y en las tablas de proveedores tengan operaciones asociadas en la API pública. El [comando de auditoría](internal/cmd/audit/main.go) dejó de añadir filas especiales para `Reach`. La [matriz](docs/README/API-MATRIX.csv) contiene las 972 combinaciones de 27 proveedores y 36 operaciones. Solo desaparecieron las dos filas obsoletas.
- **Verificación.** Pasaron las [pruebas del núcleo y del ejemplo](ENTORNO-PRUEBAS.md#2026-12-22--f63--solicitudes-http-de-lectura). Se mantienen las solicitudes de comprobación con cuentas reales en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access). La decisión conserva las capacidades de los adaptadores.

**Siguiente paso.** F6.4. Contrastar los marcadores de [listados de OSS](services/oss/storage.go) con el [contrato de reanudación](docs/README/ARCHITECTURE.md#72-continuable-interface). Probar el límite entre páginas y las cargas simultáneas de una misma clave antes de exponer un token. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-22 · F6.4 · Reanudación en OSS, OBS y Azure Blob

Sobre `5264aec`, se retomó el trabajo en curso de OSS y se reprodujo la falta de puntos de reanudación en OBS y Azure Blob. La [prueba compartida](tests/continuation.go) escribe 201 claves en un directorio de trabajo desechable. Reabre el listado por prefijo y por directorio a partir del token, comprueba el orden de las 201 claves y verifica el fin de la iteración. Pasó con OSS Emulator, con el SDK de Huawei y el de AWS contra MinIO, y con Azurite.

| Adaptador | Listados que admiten reanudación al terminar una página con más resultados |
|---|---|
| [OSS](docs/README/services/oss.md#resuming-a-listing) | Buckets, objetos por prefijo o directorio, cargas pendientes y partes de una carga. La petición firmada de listado de partes también acepta el marcador. |
| [OBS](docs/README/services/obs.md#resuming-a-listing) | Objetos por prefijo o directorio, cargas pendientes y partes de una carga. La operación de buckets del SDK devuelve una sola respuesta. |
| [Azure Blob](docs/README/services/azblob.md#resuming-a-listing) | Contenedores, blobs por prefijo o directorio y sesiones multipart. El servicio devuelve los bloques de un blob en una sola respuesta. |

Las [pruebas de OSS](services/oss/continuation_test.go) y [OBS](services/obs/multipart_test.go) comprueban que se puede continuar entre dos cargas pendientes de la misma clave. El token conserva tanto la clave como el ID de carga. S3 reutiliza la [codificación común](pkg/continuation/marker.go) y conserva el formato de sus tokens anteriores. En [Azure Blob](services/azblob/continuation_test.go) se verificó que una página intermedia descartada por el filtro de sesiones se recorre hasta encontrar la siguiente carga válida.

**Verificación.** La [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-22--f64--reanudación-en-oss-obs-y-azure-blob) identifica qué casos pasaron con cada emulador y cuáles se comprobaron con respuestas HTTP simuladas. El [contrato](docs/README/ARCHITECTURE.md#72-continuable-interface) recoge los modos y los iteradores compatibles. Las comprobaciones en los servicios comerciales figuran en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access).

**Siguiente paso.** Continuar F6.4 con [GCS](services/gcs/iterator.go). El adaptador entrega hasta 200 entradas leídas del iterador del SDK. Antes de exponer su token, comprobar que el límite visible coincide con el de la página del proveedor, incluso al filtrar objetos temporales. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-22 · F6.4 · Reanudación en GCS, Google Drive, Dropbox y Azure Files

**En curso** en `maintenance/api-audit` sobre `5264aec`, con los cambios locales de la entrada anterior. Los cuatro adaptadores ya aceptan `WithContinuationToken`. El [iterador común](docs/README/ARCHITECTURE.md#72-continuable-interface) solo expone el marcador tras entregar la última entrada visible de una página cuando el proveedor indica que hay otra.

| Adaptador | Cambios y regresiones comprobadas |
|---|---|
| [GCS](docs/README/services/gcs.md#resuming-a-listing) | El [lector de páginas](services/gcs/iterator.go) consume el búfer del SDK hasta que `PageInfo.Remaining()` llega a cero. El corte anterior de 200 entradas podía dividir una respuesta o juntar varias. Se probaron buckets, objetos por prefijo y directorio, dos cargas de la misma clave y partes de una carga. Los objetos temporales ocultos también se consumen antes de guardar el token. |
| [Google Drive](docs/README/services/gdrive.md#resuming-a-listing) | Una nueva llamada a `List` acepta el token del directorio y conserva la consulta del padre. Se comprobó una respuesta intermedia vacía con otro token. |
| [Dropbox](docs/README/services/dropbox.md#resuming-a-listing) | Los listados de carpeta y los recursivos se reanudan mediante `ListFolderContinue`. Se conservan las rutas de las subcarpetas y sus archivos. El cursor de la respuesta final con `has_more=false` queda reservado al proveedor. |
| [Azure Files](docs/README/services/azfile.md#resuming-a-listing) | Se reanudan los listados de recursos compartidos, directorios y archivos por prefijo. Antes, el modo prefijo ignoraba la ruta y algunas entradas se devolvían sin ella. Ahora `List` usa el directorio indicado por defecto, de acuerdo con la [suite compartida](tests/storager_list.go). Para filtrar nombres de archivo en un directorio se indica `ListModePrefix`. |

**Verificación.** La [bitácora del laboratorio](ENTORNO-PRUEBAS.md#2026-12-22--f64--reanudación-en-gcs-google-drive-dropbox-y-azure-files) distingue las pruebas HTTP de la integración con fake-gcs-server. La matriz no cambió. Se actualizaron las cuatro filas de [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) con las comprobaciones pendientes en los servicios reales.

En la [repetición con CephFS](ENTORNO-PRUEBAS.md#repetición-de-f64-con-cephfs) pasaron las 42 pruebas y subpruebas del adaptador y las 223 del núcleo sin omisiones. Se verificó la reanudación del listado sobre el volumen de MicroCeph.

**Dropbox con cuenta real.** En la [ejecución de integración](ENTORNO-PRUEBAS.md#2026-12-22--f64--integración-con-dropbox) se verificaron la reanudación por directorio y recursiva, las rutas anidadas y la conservación de los identificadores. También pasaron las cinco suites de almacenamiento, incluida una repetición aislada de `TestDir` tras dos errores de creación de directorios en la primera ejecución. Se comprobó que las nueve carpetas temporales ya no existían.

**Siguiente paso.** Continuar F6.4 con [COS](services/cos/storage.go). Comprobar los marcadores de objetos y partes y separar dos cargas de una misma clave mediante el [par de marcadores](pkg/continuation/marker.go). Revisar después QingStor, BOS, Kodo, US3, MinIO, OCI y Storj. Distinguir los modos en los que el SDK permite guardar una posición de aquellos en los que solo ofrece un iterador interno. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F6.4 · Cierre de la reanudación de listados

**Completada con verificación local** en `maintenance/api-audit` sobre `7df7f1a`. Se revisaron los ocho adaptadores señalados en la entrada anterior. Se encontraron además dos recorridos paginados que faltaban en esa lista. USS lee las sesiones y sus partes por páginas de 100 entradas. ZIP agrupa los resultados en páginas de 256 entradas.

Antes de los cambios, las [pruebas de reanudación](tests/continuation.go) recibían un token vacío al terminar una página con más resultados. En MinIO y US3 se leyeron los 201 objetos sin poder interrumpir y reabrir el listado. La [tabla de compatibilidad](docs/README/ARCHITECTURE.md#72-continuable-interface) distingue las posiciones que se pueden guardar después de cada entrada de los marcadores que solo se pueden guardar tras consumir la página completa.

| Adaptador | Listados reanudables y condiciones |
|---|---|
| [COS](docs/README/services/cos.md#resuming-a-listing) | Objetos por prefijo o directorio, cargas pendientes y partes. El [par de marcadores](pkg/continuation/marker.go) permite continuar entre dos cargas de la misma clave. |
| [QingStor](docs/README/services/qingstor.md#resuming-a-listing) | Objetos, cargas pendientes y buckets. Se corrigió la inversión de `Limit` y `Offset`. Un listado de directorio continúa aunque la página solo contenga subdirectorios. El SDK v4.4.0 devuelve un recuento de partes sin marcador siguiente. El desplazamiento interno de `ListMultipart` queda sin token público porque el recuento no identifica la última parte si la numeración tiene saltos. |
| [BOS](docs/README/services/bos.md#resuming-a-listing) y [Kodo](docs/README/services/kodo.md#resuming-a-listing) | Objetos y partes de una carga. Ambos rechazan un token no vacío en `ListModePart`. El SDK de BOS solo distingue la clave al paginar las cargas. Kodo busca las sesiones en el registro local de la instancia. |
| [US3](docs/README/services/us3.md#resuming-a-listing) | Objetos, cargas pendientes, partes y buckets. La consulta de buckets usa un desplazamiento cada 20 entradas y requiere un orden estable en la misma región y proyecto. |
| [MinIO](docs/README/services/minio.md#resuming-a-listing) | Objetos, cargas pendientes y partes. `ListObjectsV2` conserva juntos los archivos y los prefijos de cada respuesta. El transporte de la consulta permite cancelar la petición en curso aunque el método del SDK carezca de parámetro de contexto. |
| [OCI](docs/README/services/ocios.md#resuming-a-listing) | El listado de objetos utiliza la primera clave de la página siguiente. Los de buckets, cargas pendientes y partes utilizan `opc-next-page`. Se comprobó una página completa de cargas ajenas al prefijo. |
| [Storj](docs/README/services/storj.md#resuming-a-listing) | Uplink acepta el nombre del bucket o la ruta relativa del hijo entregado. Cada entrada proporciona un cursor. Ahora se propagan también los errores del iterador de objetos. |
| [USS](docs/README/services/uss.md#resuming-a-listing) | Se amplió la reanudación a las sesiones y partes almacenadas en directorios temporales. Las entradas internas se descartan antes de entregar los resultados. |
| [ZIP](docs/README/services/zip.md#resuming-a-listing) | El cursor de ruta recorre de nuevo el índice en orden de archivo. Al reabrir un listado de directorio reconstruye los nombres ya entregados, incluidos los directorios implícitos. |

IPFS, Memory, TAR y WebDAV entregan sus listados en una sola página. Se mantienen sin token. En particular, Memory recorre un mapa sin orden garantizado y TAR puede contener miembros con nombres repetidos.

**Verificación.** La [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-23--f64--cierre-de-la-reanudación-de-listados) distingue las simulaciones de las integraciones con MinIO y TestPlanet. La [matriz](docs/README/API-MATRIX.csv) permaneció idéntica. Se añadieron opciones a operaciones ya habilitadas. En [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access) se detallan las pruebas pendientes con acceso autorizado.

**Siguiente paso.** F6.5. Contrastar `WriteAppend` y `CommitAppend` de [Azure Blob](services/azblob/storage.go), [FS](services/fs/storage.go), [Memory](services/memory/storage.go), [OSS](services/oss/storage.go) y [QingStor](services/qingstor/storage.go) con la [suite de anexado](tests/appender.go). Comprobar qué se puede leer antes y después de confirmar, incluido el caso sin escrituras. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F6.5 · Confirmación de los anexados

**Completada con verificación local** en `maintenance/api-audit` sobre `6560c0e`. Los cinco `CommitAppend` vacíos se mantienen. `CreateAppend` ya almacena un objeto vacío y cada `WriteAppend` publica sus bytes antes de terminar, por lo que la confirmación no tiene trabajo pendiente. El [ciclo de anexado](docs/README/ARCHITECTURE.md#35-append-lifecycle) documenta las condiciones que debe cumplir una confirmación vacía y compara los diez adaptadores con `Appender`.

La suite anterior solo leía el objeto después de confirmar. La nueva [TestImmediateAppender](tests/appender.go) lee antes y después, comprueba el desplazamiento tras cada escritura e incluye el caso sin escrituras. No se aplica a Dropbox ni a COS, donde el objeto puede no existir hasta la confirmación.

- **Defecto corregido en FS y Memory.** Los datos eran visibles de inmediato, pero el desplazamiento del objeto permanecía en cero. Ahora [FS](services/fs/storage.go) toma la posición final del archivo, también tras una lectura corta de la fuente o al anexar a un objeto obtenido con `Stat`. [Memory](services/memory/storage.go) usa la longitud almacenada.
- **Errores de cierre en FS.** `WriteAppend` descartaba el error de `Close`. Ahora lo devuelve, ya que la confirmación vacía no podría informar de él. Esta rama no tiene prueba propia.
- **Límites.** La confirmación vacía no sella el objeto ni valida su estado. En FS tampoco llama a `fsync`, a diferencia de [CephFS](services/cephfs/storage.go). Una caída del sistema puede perder datos que ya eran legibles.

**Verificación.** Las [pruebas](ENTORNO-PRUEBAS.md#2026-12-23--f65--confirmación-de-los-anexados) cubren FS y Memory directamente y Azure Blob con Azurite. OSS y QingStor se probaron con un [receptor HTTP local](tests/append_handler.go) que reproduce la semántica esperada, por lo que no demuestra la del servicio real. Queda pedida en [Help wanted](docs/README/CONTRIBUTING.md#checks-that-need-provider-access). La [matriz](docs/README/API-MATRIX.csv) permaneció idéntica.

**Siguiente paso.** F6.6. Localizar los usos de [types/interceptor.go](types/interceptor.go) y decidir si se integra en los métodos generados o se retira. Probar el aislamiento de llamadas concurrentes antes de incorporarlo. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F6.6 · Alcance de los interceptores

**Completada** en `maintenance/api-audit` sobre `280bacd`. `Interceptor` y `ChainInterceptor` se mantienen como utilidad pública para el código de la aplicación. No se integran en los métodos generados.

- **Historial.** `d29c0c2` añadió el tipo en 2020 junto con el par `WithInterceptor`. La plantilla de servicios de ese cambio no lo ejecutaba. `89eb0bd` retiró el par en 2021. Hoy no hay ningún uso en el repositorio.
- **Decisión.** Integrarlo exigiría un par nuevo y regenerar los 27 proveedores sin un caso de uso conocido. La aplicación puede obtener el mismo resultado llamándolo alrededor de cada operación. Retirarlo rompería la API pública de v5. La [sección de arquitectura](docs/README/ARCHITECTURE.md#36-interceptors) documenta el uso y sus límites con los iteradores.
- **Defecto corregido.** [ChainInterceptor](types/interceptor.go) guardaba las funciones de cierre en una lista compartida por todas las llamadas. Dos operaciones solapadas podían intercambiar sus cierres, incluso sin ejecución paralela. Ahora cada llamada tiene su propia lista.

**Verificación.** Antes del cambio, [TestChainInterceptorIsolation](types/interceptor_test.go) mostró que el error de `read` llegaba a los cierres de `write`, y `TestChainInterceptorConcurrency` activó el detector de carreras. Ambas pasaron después 20 veces seguidas con `-race`. Los resultados de la raíz están en la [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-23--f66--interceptores). La [matriz](docs/README/API-MATRIX.csv) permaneció idéntica.

**Siguiente paso.** Con F6.6 terminan las tareas de la fase 6. Continuar con la [fase 7](#fase-7-sincronizar-documentación-y-publicación). F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F7.1 · Tablas de capacidades

**Completada** en `maintenance/api-audit` sobre `3837890`. Las tablas de interfaces de las 27 [fichas](docs/README/services/) se generan desde `internal/cmd/meta.go` con el [comando de auditoría](internal/cmd/audit/main.go) y la opción `-docs`.

- **Diferencias corregidas.** Las fichas omitían 46 operaciones habilitadas en 12 proveedores. Entre ellas estaban `Move` en HDFS, los anexados de Dropbox y Memory y las URL firmadas de IPFS, OSS, QingStor y S3. Ninguna ficha anunciaba operaciones deshabilitadas.
- **Formato.** Cada fila enumera sus operaciones. `Partial` queda reservado a los grupos incompletos. OneDrive y Storj pasan a `Yes` porque tienen habilitadas las siete operaciones básicas. TAR y ZIP figuran como `Partial` con sus operaciones de lectura.
- **Opciones virtuales.** Las tablas indican los proveedores que emulan directorios o enlaces solo con `WithEnableVirtualDir` o `WithEnableVirtualLink`. El dato procede de la implementación, porque la bandera de los metadatos no dice qué método la consulta.
- **Comprobación.** [TestPublishedCapabilities](internal/cmd/audit/probe_test.go) compara las fichas y las columnas de la [matriz](docs/README/API-MATRIX.csv) obtenidas del código. No necesita servidores ni compilar los proveedores.

**Verificación.** La matriz conserva sus 972 filas y solo cambió la columna `docs`. Ya no hay diferencias entre `docs` y `meta`. Los resultados están en la [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-23--f71--tablas-de-capacidades).

**Siguiente paso.** F7.2. Compilar los ejemplos del [README](README.md) y de las [fichas](docs/README/services/). Empezar por `store.(Multiparter)` y `store.(Appender)` en el README. Son [interfaces obsoletas](types/operation.deprecated.go) que S3 y Azure Blob no satisfacen aunque admitan las operaciones, por lo que esa aserción provoca un pánico. Sustituirlas por la comprobación de `Features()` y la llamada directa. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F7.2 · Ejemplos de la documentación

**Completada** en `maintenance/api-audit` sobre `7bb842c`. [TestDocumentedExamples](internal/cmd/audit/examples_test.go) comprueba los bloques `go` del [README](README.md), de [docs/README](docs/README/) y de los README de los módulos con las versiones locales de cada proveedor. También analiza las cadenas de conexión, los endpoints y las credenciales literales.

- **API.** El README usaba `store.(Multiparter)` y otras interfaces obsoletas. Ahora consulta `Features()` y llama a los métodos de `Storager`. El ejemplo de listado no terminaba al agotar el iterador. El de [FS](docs/README/services/fs.md) esperaba tres valores de `Read`.
- **Opciones.** La ficha de [GCS](docs/README/services/gcs.md) usaba `ps.WithProjectID`, que pertenece al paquete `gcs`. La de [BOS](docs/README/services/bos.md) documentaba `location`, que su fábrica no admite. La arquitectura citaba `iowrap.LimitWriter`, que no existe.
- **Módulos.** Los README de FTP, HDFS y QingStor importaban `go.beyondstorage.io`. La cadena de Google Drive tenía dos `?` y las de BOS, COS y S3 omitían opciones necesarias. Los 17 README con ejemplo contienen ahora un programa completo.
- **Fragmentos internos.** Los extractos de código interno se marcan `go ignore` y no se comprueban. Los de errores, objetos y métodos generados de [la arquitectura](docs/README/ARCHITECTURE.md) se corrigieron a mano.
- **Programas de `examples`.** El módulo no compilaba porque resolvía una versión publicada de `credential` sin `ProtocolSTS`. Se añadieron los `replace` locales de `credential` y `endpoint` en [go.mod](examples/go.mod).
- **CI.** `docs-test.yml` (sustituido por [module-test.yml](.github/workflows/module-test.yml) en F1.3) ejecuta la comprobación en cada push y pull request.

**Límites.** Los fragmentos pueden omitir importaciones comunes, repetir `:=` y dejar variables sin usar. La prueba automática no los ejecuta contra servicios. Los constructores de CephFS, FS, FTP, HDFS e IPFS no se abren porque crean directorios o necesitan un servidor, así que en ellos solo se analiza la cadena.

**Verificación.** Los ejemplos del README principal y los programas de los módulos se ejecutaron aparte contra el laboratorio con 11 proveedores. Esa ejecución mostró que FTP exige un `work_dir` existente, dato que se añadió a su [ficha](docs/README/services/ftp.md). La [sonda](internal/cmd/audit/probe.go) ignora ahora `STORAGE_EMULATOR_HOST`, que hacía fallar la de GCS. Los resultados están en la [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-23--f72--ejemplos-de-la-documentación). La [matriz](docs/README/API-MATRIX.csv) permaneció idéntica.

**Siguiente paso.** F7.3. Definir criterios verificables para Alpha, Beta y Stable a partir de las suites que ha pasado cada proveedor en [ENTORNO-PRUEBAS.md](ENTORNO-PRUEBAS.md). Contrastarlos con las tablas de estado del [README](README.md) y de [la arquitectura](docs/README/ARCHITECTURE.md). F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F7.3 · Estado de los servicios

**Completada** en `maintenance/api-audit` sobre `f4ccbc2`. [SERVICE-STATUS.md](docs/README/SERVICE-STATUS.md) recoge las reglas, la evidencia, las operaciones sin cubrir y las restricciones de los 27 servicios.

- **Reglas.** El estado combina el nivel de evidencia (real, sustituto, simulado o local) con las operaciones habilitadas que llaman las pruebas de ese nivel. Stable exige evidencia real o local, todas las operaciones cubiertas y ningún pendiente. Alpha significa que falta probar alguna operación básica.
- **Comprobación.** [TestServiceStatus](internal/cmd/audit/status_test.go) analiza las pruebas con `go/types`, aplica las reglas y compara el resultado con el [README](README.md), la [arquitectura](docs/README/ARCHITECTURE.md) y las insignias de las [fichas](docs/README/services/). Se ejecuta en `docs-test.yml` (sustituido por [module-test.yml](.github/workflows/module-test.yml) en F1.3), que sigue sin probarse en GitHub.
- **Pasan de Stable a Beta** azblob, azfile, bos, cos, dropbox, gcs, gdrive, kodo, obs, oss, qingstor y s3. Salvo Dropbox, ninguno se ha probado contra el servicio real en esta auditoría. En Dropbox falta una ejecución completa sin fallos.
- **Pasan a Stable** cephfs, hdfs, tar, webdav y zip, que eran Beta, y storj, que era Alpha. OneDrive pasa de Alpha a Beta. No queda ningún servicio en Alpha.

**Defectos corregidos.** Aparecieron al escribir las pruebas que faltaban.

- [Fetch de FS](services/fs/storage.go) rechazaba las respuestas sin `Content-Length`. Ahora copia hasta el final del cuerpo.
- `Stat` de un objeto inexistente en [BOS](services/bos/utils.go) devolvía `ErrUnexpected`. El SDK deduce el código `NotFound` cuando la respuesta a `HEAD` no tiene cuerpo, y ahora se traduce a `ErrObjectNotExist`.

**Pendiente.** `Write` en [Azure Files](services/azfile/storage.go) envía el archivo en un solo rango, y Azure admite 4 MiB por rango. Un archivo mayor debería fallar después de crear o reemplazar el destino. [Corregido el 2026-12-24](#2026-12-24--escritura-por-rangos-en-azure-files).

**Límites.** La prueba comprueba que alguna prueba llama a cada operación, no que se haya ejecutado ni aprobado. El nivel de evidencia y los pendientes se declaran a mano a partir de la [bitácora de pruebas](ENTORNO-PRUEBAS.md#2026-12-23--f73--estado-de-los-servicios). WebDAV y FTP se probaron con un solo servidor, y CephFS y HDFS con un solo nodo.

**Siguiente paso.** F7.4. Preparar la publicación del núcleo y los submódulos. F1.3 sigue pendiente para la integración continua por módulo.

### 2026-12-23 · F7.4 · Preparación de la publicación

**Completada la preparación** en `maintenance/api-audit` sobre `99b4163`. No se ha creado ni enviado ninguna etiqueta. Las versiones previstas figuran en el [registro de cambios](docs/README/CHANGELOG.md#unreleased).

**Defectos encontrados.** Los `replace` locales los ocultaban.

- Los 27 servicios exigían `v5.0.0` o `v5.0.1`, que no contienen la API añadida en esta rama. En una simulación con un proxy de módulos local, ninguno compilaba desde un proyecto externo. Ahora exigen `v5.1.0`, `credential` v1.0.1 y `endpoint` v1.2.1.
- Nueve módulos con sufijo `/vN` (azblob, bos, cos, dropbox, gcs, kodo, obs, qingstor y uss) solo tienen la etiqueta `v0.0.1`, que Go rechaza. `make next-tag-service` habría creado `v0.0.2`, también inválida.
- El [módulo ZIP](services/zip/go.mod) declaraba `github.com/rgglez/go-storage/v5/zip`, una ruta que no corresponde a su carpeta. Pasa a `github.com/rgglez/go-storage/services/zip`. La anterior nunca se pudo instalar.

**Cambios.** El [Makefile](Makefile) toma la versión mayor de `go.mod`, admite `BUMP=minor` y se detiene si falta la etiqueta de una dependencia. [TestReleaseModules](internal/cmd/audit/release_test.go) comprueba las rutas y la coherencia de las versiones exigidas. El [procedimiento](docs/README/TAGS_AND_SUBMODULES.md) describe el orden de publicación. Se completaron los `go.mod` o `go.sum` de ftp, tar, uss y zip, y se corrigió el enlace al registro de cambios en el [README](README.md).

**Compatibilidad.** No hay cambios incompatibles en la API exportada del núcleo, `credential`, `endpoint`, FS, OSS y S3, ni en los 15 módulos con versión 0. Por eso el núcleo pasa a una versión menor. Los cambios de comportamiento están en el registro de cambios. `credential` y `endpoint` no tienen cambios de código que publicar.

**Límites.** `TestReleaseModules` no detecta si la versión exigida contiene los símbolos que usa el servicio. Eso se comprobó con la [simulación](ENTORNO-PRUEBAS.md#2026-12-23--f74--simulación-de-la-publicación), que no forma parte del repositorio. La instalación desde el proxy público solo puede verificarse después de publicar.

**Siguiente paso.** Integrar la rama en `master`, publicar según el procedimiento y registrar las versiones. De las tareas del plan solo queda F1.3, la integración continua por módulo.

### 2026-12-23 · F1.3 · Pruebas por módulo en CI

**Completada** en `maintenance/api-audit` sobre `c6e53ca`. El workflow nuevo pasó en GitHub sobre `bac9831`, con los 32 módulos.

- **Informe.** [testreport](internal/cmd/testreport/main.go) compila y prueba cada módulo y separa lo aprobado, lo fallido y lo omitido con su razón. A partir de la cobertura del código generado indica qué operaciones habilitadas llegaron a su implementación. En local se usa con `make test-report`.
- **Workflow.** [module-test.yml](.github/workflows/module-test.yml) ejecuta un trabajo por módulo y une los resultados. Falla si un módulo falla o no entrega resultado. Diez servicios usan un servidor de [.github/lab](.github/lab/up.sh), cuya definición antes estaba dentro de [ENTORNO-PRUEBAS.md](ENTORNO-PRUEBAS.md#52-archivo-de-compose).

**Defectos encontrados en el CI anterior.**

- `make build-all` y `make test-all` devolvían el resultado del último módulo. El fallo de cualquier otro quedaba oculto.
- Las comprobaciones de `gofmt` y `git diff` de [build-test.yml](.github/workflows/build-test.yml) no podían fallar, porque `tee >&2` dejaba vacía la tubería que contaba las líneas. Había seis archivos generados del núcleo sin formatear.
- `make release-next` de los módulos creaba y enviaba etiquetas sin las comprobaciones de F7.4. Ahora usa los objetivos del Makefile principal.

**Defectos corregidos en Windows.** Aparecían en la última ejecución de Unit Test.

- OneDrive, FTP, HDFS, Azure Files, Storj e IPFS usaban `path/filepath` con rutas remotas. En OneDrive fallaban todas las lecturas y escrituras.
- Las cadenas `tar://` y `zip://` rechazaban rutas con letra de unidad. Lo comprueba [TestParseArchiveDrivePath](services/connection_test.go).

**Workflows eliminados.** module-test los sustituye.

- `services-test-hdfs.yml` y `services-test-ipfs.yml` no conseguían preparar su servidor. El trabajo de MinIO de `services-test-s3.yml` usaba una imagen antigua que no admite un caso de `TestCopier`.
- `docs-test.yml` repetía pruebas que ya ejecuta el módulo raíz.

**Pendiente.** Los trabajos con cuentas reales piden un runner propio (`self-hosted`). En las ejecuciones consultadas acabaron cancelados.

**Límites.** Una operación ejecutada no equivale a una operación correcta ni probada contra el proveedor real. CephFS, Storj y los proveedores sin emulador siguen omitiendo su integración en CI.

**Resultado en GitHub.** Sobre `bac9831` pasaron Build Test, Cross Build, Module Test y Unit Test en Linux y Windows. El trabajo de macOS se canceló porque GitHub no le asignó un runner.

**Siguiente paso.** Con F1.3 quedan completadas las tareas del plan. Sigue pendiente publicar las versiones de [F7.4](#2026-12-23--f74--preparación-de-la-publicación).

### 2026-12-24 · Escritura por rangos en Azure Files

**Completada con pruebas locales** en `maintenance/api-audit` sobre `bac9831`. Resuelve el pendiente anotado en F7.3.

- **Tamaño.** [Write](services/azfile/storage.go) enviaba el archivo en un solo rango y Azure admite 4 MiB. Ahora lo divide y mantiene en memoria un rango cada vez.
- **Reintentos.** Cuando el SDK repetía un rango enviaba el cuerpo vacío, porque el lector no se podía rebobinar. Afectaba a archivos de cualquier tamaño.
- **MD5.** Azure comprueba `content_md5` hasta 4 MiB. Por encima lo calcula el adaptador, que devuelve un error antes del último rango si no coincide.
- **Entrada corta.** Si el lector entrega menos bytes de los indicados se devuelve `io.ErrUnexpectedEOF`, sin reintentos.

**Límites.** No se ha comprobado contra Azure. La escritura no es atómica: un fallo deja el archivo con su tamaño final y ceros en los rangos que faltan. Está descrito en la [ficha](docs/README/services/azfile.md#writing-files), y la comprobación real en [CONTRIBUTING.md](docs/README/CONTRIBUTING.md).

**Siguiente paso.** Integrar la rama en `master` y publicar las versiones de [F7.4](#2026-12-23--f74--preparación-de-la-publicación).

### 2026-12-24 · Firma V4 de OSS

**Completada con pruebas locales** en `maintenance/api-audit` sobre `5284101`. El adaptador solo firmaba con V1, que Alibaba Cloud [retiró](https://www.alibabacloud.com/en/notice/notice_on_the_discontinuation_of_the_oss_v1_signature_algorithm_40f) en 2025 para cuentas y buckets nuevos.

- **Región.** [El cliente](services/oss/utils.go) firma con V4 si conoce la región. La deduce del endpoint regional o la recibe con el par `location`, que es nuevo en OSS.
- **Compatibilidad.** Los endpoints que no indican la región siguen con V1 si no se define `location`: dominios propios, aceleración, doble pila y nube financiera. Los buckets antiguos detrás de esos endpoints no cambian.
- **SDK.** Se actualizó de v3.0.1 a v3.0.2. La versión anterior no admite V4 en las URL y las habría devuelto sin firmar.
- **Caducidad.** Las URL con V4 duran siete días como máximo. Un plazo mayor devuelve `ErrRestrictionDissatisfied`. Las URL de lectura y escritura exigen además un segundo como mínimo, igual que las demás.

**Límites.** No se ha comprobado contra OSS. La prueba con la cuenta real está prevista para el 29 de diciembre de 2026, con los pasos de la [sección 7.1](ENTORNO-PRUEBAS.md#71-preparación-de-las-cuentas-reales).
