# Tareas de Jira

Define `JIRA_EMAIL` y `JIRA_API_TOKEN` en el entorno o en un archivo `.env`
local. Puedes usar `.env.example` como punto de partida.

```bash
software-factory --jira 'https://your-company.atlassian.net/browse/ENG-123'
```

El resumen y la descripción de la incidencia sustituyen a la tarea local en
todas las etapas. No se incluyen comentarios ni adjuntos. Los documentos de
apoyo siguen aplicándose y `software-factory.json` sigue siendo obligatorio.

Consulta la [configuración de Jira](#jira-setup) para preparar las credenciales.

## Configuración de Jira {#jira-setup}

Crea un token de API con la cuenta de Atlassian que puede leer la incidencia.
Software Factory se conecta directamente a tu sitio `atlassian.net` y usa un token
de API sin ámbitos. Consulta la [guía de tokens de API de Atlassian](https://support.atlassian.com/atlassian-account/docs/manage-api-tokens-for-your-atlassian-account/#Create-an-API-token).

1. Abre la [página de tokens de API de Atlassian](https://id.atlassian.com/manage-profile/security/api-tokens).
2. Selecciona **Create API token** y escribe un nombre, por ejemplo **Software Factory**.
3. Elige una fecha de vencimiento, selecciona **Create** y copia el token.

Define el correo y el token en el entorno o en un archivo `.env` en la raíz
del proyecto. Guarda el token fuera de Git.

```dotenv
JIRA_EMAIL=you@example.com
JIRA_API_TOKEN=your-api-token
```

Usa la URL completa de la incidencia, por ejemplo
`https://your-company.atlassian.net/browse/ENG-123`.
Debe usar HTTPS y la dirección `.atlassian.net` de tu sitio Jira Cloud.

Vuelve a pasar `--jira` al [continuar o recuperar el flujo](../workflow.md).

```bash
software-factory continue --jira 'https://your-company.atlassian.net/browse/ENG-123'
```
