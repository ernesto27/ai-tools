import assert from "node:assert/strict";
import { readFileSync, statSync } from "node:fs";
import { join } from "node:path";

export async function runDesktopApiKeyChecks(browser, fixture) {
  const scoped = (provider) => '[data-testid="desktop-api-key-' + provider + '"]';
  const settings = '[data-testid="nav-settings"]';
  const openConfig = '//nav[@data-testid="main-nav"]//button[normalize-space(.)="Config"]';
  const configSave = '[data-testid="save-repo-api-key-preferences"]';
  const appData = join(fixture.environment.XDG_DATA_HOME, "com.ernesto.desktop-app");
  const credentials = join(appData, "credentials.json");
  const projectConfig = join(fixture.repo, "software-factory.json");
  const originalProjectConfig = readFileSync(projectConfig, "utf8");

  async function click(selector) {
    const element = await browser.$(selector);
    await element.waitForDisplayed({ timeout: 15_000 });
    await element.scrollIntoView({ block: "nearest" });
    await element.waitForClickable({ timeout: 15_000 });
    await element.click();
  }

  async function text(selector, expected) {
    await browser.waitUntil(async () => {
      const element = await browser.$(selector);
      return await element.isExisting() && await element.getProperty("innerText") === expected;
    }, {
      timeout: 15_000,
      timeoutMsg: `Expected ${selector} to show ${expected}`,
    });
  }

  await click(settings);
  for (const [provider, key] of [["codex", "fixture-codex"], ["claude", "fixture-claude"]]) {
    const form = scoped(provider);
    await text(form + ' [data-testid="key-status"]', "No key saved");
    const input = await browser.$(form + " input");
    assert.equal(await input.getAttribute("type"), "password");
    await input.scrollIntoView({ block: "nearest" });
    await input.setValue(key);
    await click(form + ' button[type="submit"]');
    await text(form + ' [data-testid="key-status"]', "Key saved");
    assert.equal(await input.getValue(), "");
  }
  assert.equal(statSync(credentials).mode & 0o777, 0o600);

  const codexInput = scoped("codex") + " input";
  const replacement = await browser.$(codexInput);
  await replacement.scrollIntoView({ block: "nearest" });
  await replacement.setValue("fixture-replacement");
  await click(scoped("codex") + ' button[type="submit"]');
  await text("#desktop-api-keys-title ~ [role=status]", "Codex API key saved.");
  assert.deepEqual(JSON.parse(readFileSync(credentials, "utf8")), {
    codex: "fixture-replacement",
    claude: "fixture-claude",
  });

  const repoButton = 'nav[data-testid="main-nav"] [data-sidebar-repo="' + fixture.repo + '"] > button';
  await (await browser.$(repoButton)).waitForDisplayed();
  if (await (await browser.$(repoButton)).getAttribute("aria-expanded") !== "true") {
    await click(repoButton);
  }
  await click(openConfig);
  const codex = await browser.$("#repo-api-key-codex");
  const claude = await browser.$("#repo-api-key-claude");
  await codex.waitForExist({ timeout: 15_000 });
  assert.equal(await codex.isSelected(), false);
  assert.equal(await claude.isSelected(), false);
  await click('label:has(#repo-api-key-codex)');
  await click(configSave);
  await text("#repo-api-keys-title ~ form [role=status]", "API key preferences saved.");
  assert.equal(readFileSync(projectConfig, "utf8"), originalProjectConfig);
  const repos = JSON.parse(readFileSync(join(appData, "repos.json"), "utf8"));
  assert.deepEqual(repos.find((repo) => repo.path === fixture.repo).savedApiKeys,
    { codex: true, claude: false });

  await click(settings);
  await text(scoped("codex") + ' [data-testid="key-status"]', "Key saved");
  assert.equal(await (await browser.$(codexInput)).getValue(), "");
  await click(scoped("codex") + ' button[type="button"]');
  await text(scoped("codex") + ' [data-testid="key-status"]', "No key saved");
  await text(scoped("claude") + ' [data-testid="key-status"]', "Key saved");
  await click(scoped("claude") + ' button[type="button"]');
  await text(scoped("claude") + ' [data-testid="key-status"]', "No key saved");
  assert.deepEqual(JSON.parse(readFileSync(credentials, "utf8")), {});

  await click(openConfig);
  await (await browser.$("#repo-api-key-codex")).waitForExist({ timeout: 15_000 });
  assert.equal(await (await browser.$("#repo-api-key-codex")).isSelected(), true);
  assert.equal(await (await browser.$("#repo-api-key-claude")).isSelected(), false);
  await click('label:has(#repo-api-key-codex)');
  await click(configSave);
  await text("#repo-api-keys-title ~ form [role=status]", "API key preferences saved.");
}
