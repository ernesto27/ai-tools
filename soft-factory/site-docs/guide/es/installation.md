# Instalación

## Requisitos

Software Factory admite **Linux x86_64** y **macOS con Intel y Apple Silicon**.

- Git instalado y un proyecto en el que trabajar.
- [Agent Sandbox instalado y configurado](https://ernesto27.github.io/ai-tools/es/installation.html).
- Docker en ejecución y [autenticación configurada para cada agente](configuration.md#sandbox-settings-transport).

## Instala Software Factory

Abre una terminal y ejecuta:

```bash
curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/install.sh | bash
```

El instalador instala la versión más reciente. Sigue las instrucciones que
muestre para poder ejecutar `software-factory` desde tu terminal.

## Comprueba la instalación

```bash
software-factory --version
software-factory doctor
```

El primer comando muestra la versión instalada. El segundo comprueba la
presencia de Agent Sandbox, Git y Docker. Si falta alguna herramienta,
instálala antes de empezar tu primera tarea.

## Configura un servidor Ubuntu {#ubuntu-server}

Usa el instalador para servidores en un servidor o una máquina virtual Ubuntu
x86_64 con systemd. Ejecútalo con la cuenta que usará Software Factory. Esa cuenta
necesita acceso a `sudo`.

```bash
curl -fsSL -o install.sh \
  https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/remote/install.sh &&
bash install.sh
```

El instalador configura Git, Docker, Agent Sandbox y Software Factory. Inicia
Docker, añade tu cuenta al grupo `docker` e incorpora `~/.local/bin` al PATH
de futuras sesiones de inicio de Bash. Vuelve a conectarte por SSH y comprueba
el acceso:

```bash
docker info
software-factory doctor
```

Configura la [autenticación del agente](configuration.md#sandbox-settings-transport)
para la cuenta del servidor que ejecuta Software Factory. Luego [configura tu primera tarea](first-run.md). Usa los
[flujos en segundo plano](reference.md#background-workflows) para que una
ejecución siga después de desconectarte.

## Actualiza {#update}

Para obtener la versión más reciente:

```bash
software-factory update
```

A continuación, [configura tu primera tarea](first-run.md).
