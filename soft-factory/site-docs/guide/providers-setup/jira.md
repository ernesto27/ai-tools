# Jira tasks

Set `JIRA_EMAIL` and `JIRA_API_TOKEN` in your environment or in a local `.env` file. You can use `.env.example` as a starting point.

```bash
software-factory --jira 'https://your-company.atlassian.net/browse/ENG-123'
```

The issue summary and description replace the local task for every stage. Comments and attachments are not included. Supporting documents still apply, and `software-factory.json` is still required.

See [Jira setup](#jira-setup) for credentials and configuration.

## Jira setup

Create an API token using the Atlassian account that can read the issue.
Software Factory connects directly to your `atlassian.net` site, which uses an
API token without scopes. See [Atlassian’s API token guide](https://support.atlassian.com/atlassian-account/docs/manage-api-tokens-for-your-atlassian-account/#Create-an-API-token).

1. Open [Atlassian API tokens](https://id.atlassian.com/manage-profile/security/api-tokens).
2. Select **Create API token** and give it a name such as **Software Factory**.
3. Choose an expiration date, select **Create**, and copy the token.

Set the email and token in the environment or in a project-root `.env` file.
Keep the token out of Git.

```dotenv
JIRA_EMAIL=you@example.com
JIRA_API_TOKEN=your-api-token
```

Use the full issue URL, such as
`https://your-company.atlassian.net/browse/ENG-123`.
The URL must use HTTPS and your Jira Cloud site's `.atlassian.net` address.

Pass `--jira` again when you [continue or resume the workflow](../workflow.md).

```bash
software-factory continue --jira 'https://your-company.atlassian.net/browse/ENG-123'
```
