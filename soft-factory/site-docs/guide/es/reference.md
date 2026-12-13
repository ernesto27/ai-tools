# Comandos y opciones

Ejecuta los comandos del flujo de trabajo desde la carpeta del proyecto.

| Comando | Comportamiento |
| --- | --- |
| `software-factory` | Implementa usando `run.branch`, revisa código y seguridad, clasifica el riesgo y explica los cambios. |
| `software-factory continue` | Continúa la implementación y todas las etapas habilitadas usando `resume.branch`. |
| `software-factory resume <path>` | Recupera una ejecución registrada desde su estado guardado y añade registros a la misma carpeta; usa `resume.branch`. |
| `software-factory doctor` | Busca `agent-sandbox`, `git` y `docker` en `PATH`; no requiere configuración. |
| `software-factory update` | Instala la última versión mediante el instalador incluido. |
| `software-factory check-version` | Consulta GitHub para buscar una versión estable más nueva y muestra JSON con `latest` y `newer`. |
| `software-factory audit --log /ruta/absoluta/a/etapa.log` | Genera un informe de auditoría HTML junto al registro usando el worktree existente de `resume.branch` o de la `branch` compartida. |
| `software-factory audit ps [--json]` | Lista las auditorías activas con su PID, ruta del proyecto, rama y ruta del registro. Con `--json`, muestra un arreglo JSON. |
| `software-factory scheduled-task` | Crea, edita, elimina o lista [flujos programados](#scheduled-tasks). |
| `software-factory ps [--json]` | Lista tus flujos activos y el último estado de sus etapas. Con `--json`, muestra un arreglo JSON. Consulta [Leer las listas de procesos desde scripts](#script-the-process-lists). |
| `software-factory stage NOMBRE --project RUTA --branch NOMBRE` | Ejecuta exactamente una etapa sobre una rama existente, fuera del orden del pipeline. Consulta [Ejecutar una etapa](#ejecutar-una-etapa). |
| `software-factory stop --project RUTA --branch NOMBRE [--wait]` | Solicita la detención ordenada de un flujo activo. Con `--wait`, espera a que termine. |

| Opción | Propósito |
| --- | --- |
| `--jira URL` | Usa una [incidencia de Jira Cloud](providers-setup/jira.md) como tarea del flujo. |
| `--trello URL` | Usa el título y la descripción de una tarjeta de Trello como tarea en el flujo predeterminado, `continue`, `resume` o `stage`. |
| `--file PATH` | Ejecuta el flujo predeterminado con un archivo de tarea local y una rama nueva. |
| `--image PATH` | Añade una imagen solo para la implementación; se puede repetir en el flujo predeterminado, en `continue` o en `stage implementation`. |
| `--dry-run` | Muestra una tabla de etapas con acciones, agentes y publicación prevista, seguida de la configuración y la tarea compartida. No ejecuta el flujo. No se puede combinar con `--detach`. |
| `--detach` | Inicia el flujo predeterminado, `continue`, `resume` o `stage` en segundo plano en Linux o macOS. |
| `--no-verification` | Omite las instrucciones automáticas de verificación de Agent Sandbox en el flujo predeterminado, `continue`, `resume` o `stage`. Los archivos de verificación existentes aún pueden adjuntarse a un PR. |
| `-c`, `--config PATH` | Lee este archivo de configuración en lugar de `software-factory.json`; disponible para el flujo predeterminado, `continue`, `resume`, `stage` y `audit`. |
| `-v`, `--version` | Muestra la etiqueta de la versión o `dev` para una compilación local. |
| `-h`, `--help` | Muestra la ayuda del comando. |

Pasa `--image` una vez por imagen. Las imágenes se añaden, en el orden indicado,
después de `agentSandbox.run.image` en el flujo predeterminado o de
`agentSandbox.resume.image` en `continue`. Solo se usan en la ejecución actual y
no se envían a las etapas posteriores. Las rutas relativas se resuelven desde la
raíz del proyecto, incluso con `--config`. Pon entre comillas los nombres con
espacios. Las comas son parte del nombre, no separadores. No se admiten rutas
vacías o que solo contengan espacios en blanco. Puedes combinar `--image` con `--jira` o `--trello`.

```bash
software-factory continue --image 'screenshots/before, desktop.png' --image screenshots/after.png
```

## Ejecutar una etapa

`stage` ejecuta exactamente una etapa sobre una rama existente, en cualquier
momento, en lugar del pipeline completo. Igual que `stop`, requiere `--project`
y `--branch`.

```bash
software-factory stage codeReview --project /ruta/al/proyecto --branch fix-login
```

- Los nombres de etapa distinguen mayúsculas: `implementation`, `codeReview`,
  `securityReview`, `riskClassification`, `reviewChanges`. Otros nombres se
  rechazan con la lista de etapas válidas. Se ejecuta una etapa por llamada.
- Factory trabaja desde `--project`: `software-factory.json` (o `--config`),
  `.env`, skills, documentos y registros se resuelven ahí, así que puedes
  ejecutarlo desde cualquier directorio.
- `implementation` retoma la rama con la configuración de `agentSandbox.resume`,
  como `continue`. `--image` solo se acepta con `implementation`.
- `riskClassification` usa solo informes de revisión producidos en la misma
  invocación. Sola, se ejecuta sin evidencia de revisión; no reutiliza informes
  de ejecuciones anteriores.
- La etapa seleccionada se ejecuta aunque `stages.<name>.disabled` sea `true`.
- Los registros van a una carpeta `stage-<marca-de-tiempo-local>` que lista solo
  la etapa seleccionada. Tras una etapa exitosa, la comprobación de archivos
  críticos y el resumen de ejecución en el pull request se ejecutan como en un
  flujo completo.

Para Trello, define `TRELLO_API_KEY` y `TRELLO_API_TOKEN` en el entorno o en
el archivo `.env` de la raíz del proyecto. Usa un token de solo lectura de
una cuenta que pueda abrir la tarjeta. Consulta la [configuración de Trello](providers-setup/trello.md)
para crear la clave y el token. Elige una sola fuente de tarea por
ejecución entre `--trello`, `--jira` y `--file`.

```bash
software-factory --trello 'https://trello.com/c/Ab12Cd34/fix-login'
```

De forma predeterminada, Software Factory lee `software-factory.json` desde la raíz
del proyecto, incluidos los ajustes `agentSandbox`. Pasa `--config` para usar
otro archivo:

```bash
software-factory --config configs/staging.json
```

Las rutas relativas de ese archivo siguen siendo relativas a la raíz del
proyecto, no a la carpeta del archivo. Las tareas programadas pueden usar un
archivo personalizado mediante una ruta absoluta en `--config`.
Software Factory pasa los ajustes admitidos del sandbox mediante opciones, sin
generar un archivo de configuración del sandbox.
Consulta los [detalles de autenticación y transporte](configuration.md#sandbox-settings-transport).

Consulta la [configuración](configuration.md) para las propiedades JSON y los
[informes](reports.md) para las ubicaciones de salida y los estados de revisión.

## Ejecutar un flujo de trabajo en segundo plano {#background-workflows}

Ejecuta `software-factory --detach` desde la carpeta del
proyecto. El comando muestra el PID del proceso y devuelve el control a la
terminal. Consulta los [registros de ejecución](reports.md#execution-logs)
para ver la salida de las etapas. Instala `agent-sandbox` antes de iniciar
un flujo en segundo plano.

Ejecuta `software-factory ps` desde cualquier carpeta para ver el PID, la ruta
del proyecto, la rama y el último resultado registrado de los flujos activos
en primer y segundo plano. Hasta que se registre un resultado de etapa,
`ps` muestra `RUNNING` en la columna de etapa y `PENDING` en la de estado.

Para detener una ejecución, usa la ruta del proyecto y la rama exacta que
muestra `ps`:

```bash
software-factory stop --project "/ruta/al/proyecto" --branch fix-login
```

El comando solicita la detención cuando coincide exactamente un flujo activo y
termina de inmediato. Vuelve a consultar `ps` para confirmar que el proceso
terminó, o agrega `--wait` para esperar hasta que el flujo finalice:

```bash
software-factory stop --project "/ruta/al/proyecto" --branch fix-login --wait
```

Con `--wait`, el comando muestra `Workflow stopped` cuando el proceso termina.
Si el flujo sigue en ejecución después de 60 segundos, falla con
`workflow PID N is still running after 1m0s` y deja el flujo en ejecución.
Para retomar la
ejecución interrumpida, consulta la
[guía de recuperación](workflow.md#resume-a-failed-or-interrupted-run).

### Leer las listas de procesos desde scripts {#script-the-process-lists}

Agrega `--json` a `ps` o `audit ps` cuando otro programa lea la lista. Cada
comando muestra un arreglo JSON, con un objeto por proceso activo, y muestra
`[]` cuando no hay nada activo:

```bash
software-factory ps --json
# [{"pid":4821,"project":"/ruta/al/proyecto","branch":"fix-login"}]

software-factory audit ps --json
# [{"pid":4907,"project":"/ruta/al/proyecto","branch":"fix-login","log":"/ruta/a/etapa.log"}]
```

Los objetos de flujo no incluyen las columnas de etapa ni de estado. Si falla
la consulta, el error se escribe en stderr, el comando termina con un código
distinto de cero y no se escribe nada en stdout. Sin `--json`, ambos comandos
muestran la tabla habitual.

## Programar un flujo de trabajo {#scheduled-tasks}

En Linux o macOS, ejecuta estos comandos desde la carpeta del proyecto.
El ejecutable instalado `software-factory` debe estar en tu `PATH` al crear
o editar una tarea, y `agent-sandbox` debe
estar en el `PATH` de cron cuando se ejecute.

```sh
software-factory scheduled-task create --name weekday-morning --file task.txt --cron '30 8 * * 1-5'
software-factory scheduled-task edit --name weekday-morning --file task.txt --cron '0 9 * * 1-5'
software-factory scheduled-task delete --name weekday-morning
```

El primer comando programa la tarea para las 8:30 de lunes a viernes. El
segundo cambia la hora a las 9:00. Los nombres son únicos dentro del proyecto.
Usa una ruta relativa o absoluta para `--file` y pon entre comillas la
expresión de cinco campos de `--cron`. Para cambiar solo el archivo de tarea,
omite `--cron` para conservar el horario.

Usa una ruta absoluta en `--config` al crear o editar una tarea con una
configuración personalizada. Software Factory comprueba el archivo seleccionado
antes de guardar. Al editar, omite ambas opciones de configuración para
conservar la selección actual.

```sh
software-factory scheduled-task create --name nightly --file task.txt --cron '0 22 * * *' --config '/ruta/a/configs/nightly.json'
software-factory scheduled-task edit --name nightly --file task.txt --default-config
```

`--default-config` elimina la selección personalizada. La próxima ejecución
usa el archivo `software-factory.json` del repositorio.

Desde cualquier carpeta, usa `list` con la ruta del repositorio. Las rutas
relativas se resuelven desde la carpeta actual.

```sh
software-factory scheduled-task list --path /ruta/al/repositorio
```

El comando imprime un arreglo JSON con las tareas guardadas, incluidas las
pendientes de instalación en crontab. Si el repositorio no tiene tareas
guardadas, devuelve `[]`.
La salida JSON incluye `configPath` con la ruta absoluta cuando se seleccionó
un archivo personalizado. Las tareas que usan la configuración predeterminada
omiten ese campo.

Cada ejecución comienza en la carpeta del proyecto y usa el archivo programado
como tarea. En cada inicio, lee el contenido actual de la configuración
personalizada o del archivo predeterminado del repositorio. Cada ejecución
tiene una rama nueva que se usa en todas las etapas habilitadas.

Usa `crontab -l` para ver las tareas instaladas. La salida de cron, incluidos
los errores de inicio, se añade a
`~/.config/software-factory/scheduled-tasks/cron-output.log`. Consulta los
[informes](reports.md) para ver los registros y resúmenes de las etapas.
