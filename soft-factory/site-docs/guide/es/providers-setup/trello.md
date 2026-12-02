# Tareas de Trello

Usa el título y la descripción de una tarjeta de Trello como tarea en cada etapa
habilitada. `software-factory.json` sigue controlando el flujo y los documentos de apoyo.

```bash
software-factory --trello 'https://trello.com/c/Ab12Cd34/fix-login'
```

## Configuración de Trello {#trello-setup}

### Crea una clave de API

1. Abre el [portal de aplicaciones de Trello](https://trello.com/apps/admin) y crea una aplicación en un espacio de trabajo que administres.
2. Selecciona la opción para una aplicación sin funciones de Power-Up y completa el registro.
3. Abre **Trello Auth**, genera una clave de API y cópiala.

Consulta la [guía de gestión de aplicaciones de Trello](https://developer.atlassian.com/cloud/trello/guides/power-ups/managing-apps/).

### Autoriza un token de solo lectura

Reemplaza `YOUR_API_KEY` por la clave que copiaste. Abre la URL resultante con una
cuenta de Trello que pueda abrir la tarjeta. Revisa el permiso de lectura,
selecciona **Allow** y copia el token. En este ejemplo, el token vence a los 30 días.
Consulta las [opciones de autorización de Trello](https://developer.atlassian.com/cloud/trello/guides/rest-api/authorization/).

```text
https://trello.com/1/authorize?expiration=30days&scope=read&response_type=token&key=YOUR_API_KEY
```

### Configura tus credenciales

Define estas variables en el entorno o en un archivo `.env` en la raíz del
proyecto. Guarda el token fuera de Git.

```dotenv
TRELLO_API_KEY=your-api-key
TRELLO_API_TOKEN=your-read-only-token
```

Copia el enlace HTTPS de la tarjeta en Trello. Vuelve a pasar `--trello` y el
enlace de la tarjeta al [continuar o recuperar el flujo](../workflow.md).
