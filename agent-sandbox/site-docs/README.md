# Maintaining the user guide

The English and Spanish user-facing website lives in `site-docs/guide/` and is built with
[VitePress](https://vitepress.dev/).
`../docs/architecture.md` remains a separate developer reference and is not
included in the published website.

Site content, configuration, npm dependencies, and generated files are contained
in `site-docs`. The deployment workflow stays in the repository root's
`.github/workflows/` directory because GitHub Actions discovers workflows there.

## Preview and check locally

From the `agent-sandbox` module directory, with Node.js 22 or newer and npm:

```bash
cd site-docs
npm ci
npm run docs:dev
```

Open `http://localhost:5173/ai-tools/` (or the address printed in the terminal).
The preview updates automatically when you edit a page. Press Ctrl+C to stop it.
To validate Markdown links and build the production website:

```bash
npm run docs:build
npm run docs:preview
```

The second command serves the built website at the address printed in the
terminal, normally `http://localhost:4173/ai-tools/`.
Output goes to the ignored `guide/.vitepress/dist/` directory within `site-docs`.
Edit `guide/.vitepress/config.mjs` to change navigation or appearance.
The custom theme lives in `guide/.vitepress/theme/`: `style.css` defines the
shared visual style, and `DocsHome.vue` defines the landing page. Guide pages
remain Markdown files. The terminal mark is in `guide/public/mark.svg`.
Keep examples aligned with CLI flags and behavior; check `--help` and source
when updating documentation. Commit `package-lock.json` when dependencies change
so local and CI builds use the same versions.

The Vite override in `package.json` replaces VitePress 1.x's older Vite 5
dependency with a patched release. Keep it until VitePress supports a patched
version directly, and verify both the build and preview when updating it.

## Languages

English pages remain directly under `guide/` at `/ai-tools/`. Spanish pages live
under `guide/es/` at `/ai-tools/es/`. The language menu switches to the same page
in the other language. Section IDs are shared across translations so links to
specific sections keep working when switching languages.

When adding or changing a guide page, update both language versions and the
corresponding navigation in `guide/.vitepress/config.mjs`. Keep command names,
flags, JSON keys, and literal output unchanged in translations. For translated
headings, preserve the original English section ID with `{#section-id}`.

The homepage shares `guide/.vitepress/theme/DocsHome.vue` between languages;
its Spanish text is in `home-es.js` beside the component. Homepage links follow
the selected language and respect the Pages base path. Navigation, interface,
and local-search translations are configured in `config.mjs`. Other tools linked
from the top navigation keep their own documentation and language settings.

Run `npm run docs:build` to validate both languages, then check language switching,
search, and homepage controls in the preview, including a narrow mobile viewport.

## Enable GitHub Pages

The repository has one Pages site. This workflow publishes the guide at
`https://ernesto27.github.io/ai-tools/`, using the repository's project URL.
Check for an existing Pages site before enabling or replacing a deployment.

1. Commit the documentation and `.github/workflows/ai-tools-docs.yml`
   before creating the release tag.
2. In `ernesto27/ai-tools`, open **Settings → Pages → Build and deployment**
   and select **GitHub Actions** as the source.
3. In **Settings → Environments → github-pages → Deployment branches and tags**,
   select **Selected branches and tags**. Keep a **Branch** rule for `master`
   and add separate **Tag** rules for `agent-sandbox-v*` and
   `software-factory-v*` and `desktop-v*`. Branch rules do not allow
   tags with the same name pattern; the tag rule must be added separately.
4. Push a stable `agent-sandbox-vMAJOR.MINOR.PATCH` or
   `software-factory-vMAJOR.MINOR.PATCH` or `desktop-vMAJOR.MINOR.PATCH` tag, or open
   **Actions → AI Tools Documentation → Run workflow** and select `master`
   for a manual deployment.
5. Wait for `build` and `deploy` to succeed. The `github-pages` deployment
   environment reports the published URL.

This uses GitHub's [custom Pages workflow](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages).
No personal server or separate hosting account is needed. If environment
protection rules require approval, approve the deployment in GitHub.

The shared workflow checks for dead Markdown links and builds all three guides on
release tag pushes and manual runs. Stable release tags for any of the three tools deploy
all three sites from the tagged commit; manual deployment is allowed only from
`master`. Branch pushes and pull requests do not trigger the workflow.
Agent Sandbox stays at `/ai-tools/`, and Software Factory is included at
`/ai-tools/soft-factory/`. The uploaded artifact contains only the generated
websites, not repository files or local configuration.

If the repository moves or uses a custom domain, update `base` and the sitemap
hostname in `guide/.vitepress/config.mjs`. If the default branch changes, update the
workflow and the edit-link pattern.
