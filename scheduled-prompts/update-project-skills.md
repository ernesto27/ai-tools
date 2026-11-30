Update the project skills in `agent-sandbox`, `desktop-app`, and `soft-factory`. Run this command from inside each project directory:

```bash
env -u GIT_DIR -u GIT_COMMON_DIR -u GIT_WORK_TREE \
  npx --yes skills@1.9.1 update --project --yes
```

Clearing these Git variables for this command lets `skills update` clone upstream skill repositories into its own temporary directories.

Run all three updates without asking for input, and continue with the remaining projects if one fails. Report the result for each project and flag any errors.
