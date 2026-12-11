import { toggleThemeInSettings } from "./themeChecks.js";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

export async function runModelAutocompleteChecks(browser, fixture, artifacts) {
  const configPath = join(fixture.repo, "software-factory.json");
  const original = readFileSync(configPath, "utf8");
  const nav = (label) => `//nav[@data-testid="main-nav"]//button[normalize-space(.)="${label}" and not(@data-testid="nav-global-config")]`;
  const sharedAgent = '(//main//label[normalize-space(text())="Agent"]/select)[1]';
  const model = () => browser.$("#default-model");
  const stage = () => browser.$("#implementation-model");
  const stageAgent = () => browser.$('fieldset[aria-label="Implement settings"] > label:first-child select');
  const save = () => browser.$('//main//header//button[normalize-space(.)="Save"]');
  let completed = false;

  async function waitForSavedConfig() {
    await browser.waitUntil(async () =>
      await (await browser.$('main header [role="status"]')).getText() === "Saved",
      { timeout: 15_000 });
  }

  async function reloadConfig() {
    await (await browser.$(nav("New run"))).click();
    await (await browser.$(nav("Config"))).click();
    await waitForSavedConfig();
  }

  async function chooseAgent(value) {
    await (await browser.$(sharedAgent)).selectByAttribute("value", value);
  }

  async function ids(listId = "default-model-suggestions") {
    const values = [];
    for (const option of await browser.$$(`#${listId} [role=option]`)) {
      values.push(await option.getProperty("innerText"));
    }
    return values;
  }

  async function captureDropdown(input, name) {
    const startingTheme = await browser.execute(() => document.documentElement.dataset.theme);
    const startingSize = await browser.getWindowSize();
    const inputId = await input.getAttribute("id");
    // Theme selection now leaves the form, so persist edits before navigating.
    await (await save()).click();
    await waitForSavedConfig();

    async function openDropdown() {
      const field = await browser.$(`#${inputId}`);
      await field.scrollIntoView({ block: "center" });
      await field.click();
      const listId = `${inputId}-suggestions`;
      await (await browser.$(`#${listId}`)).waitForDisplayed({ timeout: 5_000 });
      assert.equal(await field.getAttribute("aria-controls"), listId);
      return listId;
    }

    for (const theme of ["light", "dark"]) {
      if (await browser.execute(() => document.documentElement.dataset.theme) !== theme) {
        await toggleThemeInSettings(browser);
        await waitForSavedConfig();
      }
      await assertPopupInViewport(await openDropdown());
      await browser.saveScreenshot(join(artifacts, `model-autocomplete-${name}-${theme}.png`));
      await browser.setWindowSize(900, startingSize.height);
      await assertPopupInViewport(await openDropdown());
      await browser.saveScreenshot(join(artifacts, `model-autocomplete-${name}-${theme}-narrow.png`));
      await browser.setWindowSize(startingSize.width, startingSize.height);
    }
    if (await browser.execute(() => document.documentElement.dataset.theme) !== startingTheme) {
      await toggleThemeInSettings(browser);
      await waitForSavedConfig();
    }
    await openDropdown();
  }

  async function assertPopupInViewport(listId) {
    const inViewport = await browser.execute((id) => {
      const bounds = document.getElementById(id)?.getBoundingClientRect();
      return !!bounds && bounds.top >= 0 && bounds.bottom <= window.innerHeight
        && bounds.left >= 0 && bounds.right <= window.innerWidth;
    }, listId);
    assert.equal(inViewport, true, "Model suggestions should fit in the viewport");
  }

  try {
    await (await model()).click();
    const codexModels = await ids();
    assert.ok(codexModels.length > 1 && codexModels.every((id) => id.startsWith("gpt-")));
    const lastCodexModel = codexModels.at(-1);
    await captureDropdown(await model(), "shared");
    for (const key of ["implementation", "codeReview", "securityReview", "riskClassification", "reviewChanges"]) {
      const input = await browser.$(`#${key}-model`);
      const listId = `${key}-model-suggestions`;
      const firstOption = `${listId}-0`;
      const lastOption = `${listId}-${codexModels.length - 1}`;
      await input.click();
      const label = await browser.execute((id) => document.getElementById(id)?.labels[0]?.textContent, `${key}-model`);
      assert.equal(label, "Model");
      assert.equal(await input.getAttribute("aria-controls"), listId);
      assert.deepEqual(await ids(listId), codexModels);
      await browser.keys("ArrowUp");
      assert.equal(await input.getAttribute("aria-activedescendant"), lastOption);
      assert.equal(await (await browser.$(`#${lastOption}`)).getAttribute("aria-selected"), "true");
      assert.equal(await (await browser.$(`#${firstOption}`)).getAttribute("aria-selected"), "false");
      await browser.keys("ArrowDown");
      assert.equal(await input.getAttribute("aria-activedescendant"), firstOption);
      assert.equal(await (await browser.$(`#${firstOption}`)).getAttribute("aria-selected"), "true");
      await browser.keys("Escape");
      assert.equal(await input.getValue(), "");
    }
    await (await model()).setValue("SOL");
    const solModels = codexModels.filter((id) => id.includes("sol"));
    assert.ok(solModels.length > 0 && solModels.length < codexModels.length);
    assert.deepEqual(await ids(), solModels);
    await browser.keys(["ArrowDown", "Enter"]);
    assert.equal(await (await model()).getValue(), solModels[0]);
    assert.equal(await (await model()).getAttribute("aria-expanded"), "false");
    await (await model()).click();
    assert.equal(await (await model()).getAttribute("aria-expanded"), "true");
    await browser.keys("Escape");

    await chooseAgent("claude");
    assert.equal(await (await model()).getValue(), solModels[0]);
    await (await model()).setValue("claude-");
    const claudeModels = await ids();
    assert.ok(claudeModels.length > 1 && claudeModels.every((id) => id.startsWith("claude-")));
    await (await browser.$('#default-model-suggestions [role=option]:first-child')).click();
    assert.equal(await (await model()).getValue(), claudeModels[0]);
    assert.equal(await (await model()).getAttribute("aria-expanded"), "false");

    // Empty stage agent inherits shared Claude; choosing Codex overrides it.
    await (await stageAgent()).selectByAttribute("value", "");
    await (await stage()).click();
    assert.deepEqual(await ids("implementation-model-suggestions"), claudeModels);
    await browser.keys("Escape");
    await (await stageAgent()).selectByAttribute("value", "codex");
    await (await stage()).click();
    assert.deepEqual(await ids("implementation-model-suggestions"), codexModels);
    await captureDropdown(await stage(), "stage");
    await browser.keys(["ArrowUp", "Enter"]);
    assert.equal(await (await stage()).getValue(), lastCodexModel);

    // Custom text and Enter without a highlighted option never force a match.
    await (await model()).setValue("custom-model-desktop-check");
    assert.equal(await (await browser.$('#default-model-suggestions [role=option]')).isExisting(), false);
    await browser.keys("Enter");
    assert.equal(await (await model()).getValue(), "custom-model-desktop-check");
    await browser.keys("Escape");
    assert.equal(await (await model()).getAttribute("aria-expanded"), "false");
    await (await model()).click();
    await browser.keys("Tab");
    assert.equal(await (await model()).getAttribute("aria-expanded"), "false");

    await (await save()).click();
    await waitForSavedConfig();
    const saved = JSON.parse(readFileSync(configPath, "utf8"));
    assert.equal(saved.agentSandbox.model, "custom-model-desktop-check");
    assert.equal(saved.stages.implementation.model, lastCodexModel);
    await reloadConfig();
    assert.equal(await (await model()).getValue(), "custom-model-desktop-check");
    assert.equal(await (await stage()).getValue(), lastCodexModel);

    // Establish the expected result independently using the desktop driver's working directory and environment.
    const cli = spawnSync("opencode", ["models"], {
      cwd: fileURLToPath(new URL("../", import.meta.url)),
      env: { ...fixture.environment, GTK_USE_PORTAL: "0" },
      encoding: "utf8",
      timeout: 30_000,
    });
    if (cli.error && cli.error.code !== "ENOENT") throw cli.error;
    const expectedModels = cli.status === 0
      ? cli.stdout.split(/\r?\n/).map((line) => line.trim()).filter(Boolean)
      : [];

    await chooseAgent("opencode");
    await (await model()).click();
    assert.equal(await (await model()).getAttribute("aria-expanded"), "true");
    assert.equal(await (await model()).getValue(), "custom-model-desktop-check");
    await browser.keys(["Control", "a"]);
    await browser.keys("Backspace");
    const openCodeStatus = (listId) => browser.$(`//*[@id="${listId}"]/following-sibling::p[@role="status"]`);
    const openCodeIds = (listId) => browser.execute((id) =>
      Array.from(document.getElementById(id).querySelectorAll('[role="option"]'), (option) => option.textContent), listId);
    const defaultList = "default-model-suggestions";
    const stageList = "implementation-model-suggestions";
    await browser.waitUntil(async () => {
      if ((await openCodeIds(defaultList)).length > 0) return true;
      const status = await openCodeStatus(defaultList);
      return await status.isExisting() && await status.getText() !== "Loading OpenCode models…";
    }, { timeout: 30_000 });
    const openCodeModels = await openCodeIds(defaultList);
    assert.deepEqual(openCodeModels, expectedModels, "OpenCode suggestions should match the CLI output");
    if (openCodeModels.length > 0) {
      await browser.keys(["ArrowDown", "Enter"]);
      assert.equal(await (await model()).getValue(), openCodeModels[0]);
    } else {
      assert.equal(
        await (await openCodeStatus(defaultList)).getText(),
        cli.status === 0
          ? "No OpenCode models available."
          : "Could not load OpenCode models. Enter a model manually.",
      );
    }
    await browser.keys(["Control", "a"]);
    await browser.keys("Backspace");
    await (await model()).addValue("custom-model-desktop-check");
    await browser.keys("Enter");
    assert.equal(await (await model()).getValue(), "custom-model-desktop-check");
    await browser.keys("Escape");

    await (await stageAgent()).selectByAttribute("value", "");
    await (await stage()).click();
    await browser.keys(["Control", "a"]);
    await browser.keys("Backspace");
    assert.deepEqual(await openCodeIds(stageList), openCodeModels);
    await browser.keys("Escape");
    await (await stageAgent()).selectByAttribute("value", "opencode");
    await (await stage()).click();
    assert.deepEqual(await openCodeIds(stageList), openCodeModels);
    await browser.keys("Escape");

    await (await browser.$('input[aria-label="Disable Implement"]')).click();
    assert.equal(await (await stage()).isEnabled(), false);
    assert.equal(await (await stage()).getAttribute("aria-expanded"), "false");

    // Clearing keeps existing inheritance/omission semantics.
    await chooseAgent("codex");
    await (await model()).click();
    await browser.keys(["Control", "a"]);
    await browser.keys("Backspace");
    assert.equal(await (await model()).getValue(), "");
    await (await save()).click();
    await waitForSavedConfig();
    assert.equal(JSON.parse(readFileSync(configPath, "utf8")).agentSandbox.model, undefined);
    completed = true;
  } finally {
    // This path belongs exclusively to the temporary navigation fixture.
    writeFileSync(configPath, original);
    if (completed) await reloadConfig();
  }
}
