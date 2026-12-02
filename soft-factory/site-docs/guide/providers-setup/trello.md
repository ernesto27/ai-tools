# Trello tasks

Use a Trello card’s title and description as the task for every enabled stage.
`software-factory.json` still controls the workflow and supporting documents.

```bash
software-factory --trello 'https://trello.com/c/Ab12Cd34/fix-login'
```

## Trello setup {#trello-setup}

### Create an API key

1. Open the [Trello App Admin Portal](https://trello.com/apps/admin) and create an app in a Workspace you administer.
2. Choose the option for an app without Power-Up capabilities and complete the registration.
3. Open **Trello Auth**, generate an API key, and copy it.

See [Trello’s app setup guide](https://developer.atlassian.com/cloud/trello/guides/power-ups/managing-apps/).

### Authorize a read-only token

Replace `YOUR_API_KEY` with the key you copied. Open the resulting URL while
signed in to a Trello account that can open the card. Review the read permission,
select **Allow**, and copy the token. This example expires after 30 days.
See [Trello’s authorization options](https://developer.atlassian.com/cloud/trello/guides/rest-api/authorization/).

```text
https://trello.com/1/authorize?expiration=30days&scope=read&response_type=token&key=YOUR_API_KEY
```

### Set your credentials

Set these variables in the environment or in a project-root `.env` file. Keep
the token out of Git.

```dotenv
TRELLO_API_KEY=your-api-key
TRELLO_API_TOKEN=your-read-only-token
```

Copy the HTTPS card link from Trello. Pass `--trello` and the card link again
when you [continue or resume the workflow](../workflow.md).
