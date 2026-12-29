import assert from "node:assert/strict";
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

// Starts and ends on the repository Config screen.
export async function runCustomPromptChecks(browser, fixture, artifacts) {
  const configPath = join(fixture.repo, "software-factory.json");
  const original = readFileSync(configPath, "utf8");
  const folder = join(fixture.repo, "custom-prompts");
  const nav = (label) => `//nav[@data-testid="main-nav"]//button[normalize-space(.)="${label}" and not(@data-testid="nav-global-config")]`;
  const modeTab = (label) => `//main//*[@role="tablist" and @aria-label="Mode"]//button[normalize-space(.)="${label}"]`;
  const marker = (stage) => browser.$(`#${stage}-custom-prompt`);
  const exists = async (selector) => await (await browser.$(selector)).isExisting();

  async function openConfig() {
    await (await browser.$(nav("New run"))).click();
    await (await browser.$("#config-preview-h")).waitForDisplayed({ timeout: 15_000 });
    await (await browser.$(nav("Config"))).click();
    await browser.waitUntil(async () =>
      await (await browser.$("#codeReview-skill")).isEnabled(), { timeout: 15_000 });
  }
  async function openNewRun() {
    await (await browser.$(nav("New run"))).click();
    await (await browser.$("#config-preview-h")).waitForDisplayed({ timeout: 15_000 });
  }
  async function listedStages() {
    await (await browser.$("#custom-prompts")).waitForDisplayed({ timeout: 15_000 });
    const items = await browser.$$("#custom-prompts li");
    return Promise.all([...items].map((item) => item.getAttribute("data-stage")));
  }

  let ownsFolder = false;
  let completed = false;
  try {
    assert.equal(await exists("[id$='-custom-prompt']"), false);

    mkdirSync(folder);
    ownsFolder = true;
    writeFileSync(join(folder, "code-review.md"), "Custom code review prompt.\n");
    writeFileSync(join(folder, "security-review.md"), "Custom security review prompt.\n");
    writeFileSync(join(folder, "implementation.md"), "Not a recognized override.\n");
    mkdirSync(join(folder, "review-changes.md"));

    await openConfig();
    await (await marker("codeReview")).waitForDisplayed({ timeout: 15_000 });
    assert.match(await (await marker("codeReview")).getText(), /Custom prompt/);
    assert.match(await (await marker("codeReview")).getText(), /custom-prompts\/code-review\.md/);
    assert.match(await (await marker("securityReview")).getText(), /custom-prompts\/security-review\.md/);
    for (const stage of ["implementation", "riskClassification", "reviewChanges"]) {
      assert.equal(await exists(`#${stage}-custom-prompt`), false);
    }
    await (await marker("codeReview")).scrollIntoView({ block: "center" });
    await browser.saveScreenshot(join(artifacts, "custom-prompts-config.png"));

    await openNewRun();
    assert.deepEqual(await listedStages(), ["codeReview", "securityReview"]);
    await browser.saveScreenshot(join(artifacts, "custom-prompts-new-run.png"));
    await (await browser.$(modeTab("Continue"))).click();
    assert.deepEqual(await listedStages(), ["codeReview", "securityReview"]);
    await (await browser.$(modeTab("Resume"))).click();
    await (await browser.$("#custom-prompts")).waitForExist({ reverse: true, timeout: 15_000 });

    // Disabled stages stay marked in Config and leave the New run list.
    writeFileSync(configPath, JSON.stringify({
      ...JSON.parse(original), stages: { codeReview: { disabled: true } },
    }));
    await (await browser.$(nav("Config"))).click();
    await (await marker("codeReview")).waitForDisplayed({ timeout: 15_000 });
    await browser.waitUntil(async () =>
      (await (await marker("codeReview")).getCSSProperty("opacity")).value === 0.5, { timeout: 15_000 });
    await openNewRun();
    assert.deepEqual(await listedStages(), ["securityReview"]);
    completed = true;
  } finally {
    writeFileSync(configPath, original);
    if (ownsFolder) rmSync(folder, { recursive: true });
    if (completed) await openConfig();
  }
  assert.equal(await exists("[id$='-custom-prompt']"), false);
}
