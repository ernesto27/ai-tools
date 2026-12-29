import { toggleThemeInSettings } from "./themeChecks.js";
import assert from "node:assert/strict";
import { existsSync, mkdirSync, readFileSync, renameSync, rmSync, unlinkSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { runModelAutocompleteChecks } from "./modelAutocompleteChecks.js";
import { runSkillAutocompleteChecks } from "./skillAutocompleteChecks.js";
import { runCustomPromptChecks } from "./customPromptChecks.js";
import { runStageTimingChecks } from "./stageTimingChecks.js";
import { runPullRequestChecks } from "./pullRequestChecks.js";
import { runWalkthroughChecks } from "./walkthroughChecks.js";
import { runLogSearchChecks } from "./runLogSearchChecks.js";
import { writeLegacyProfile } from "./legacyProfileFixture.js";

async function checkRunChanges(browser, fixture, artifacts, command, { openRuns, click, text }) {
  const tab = '//main//button[@role="tab" and normalize-space(.)="Changes"]';
  const walkthrough = '//main//button[@role="tab" and normalize-space(.)="Walkthrough"]';
  const reloadChanges = async () => {
    await click(walkthrough);
    await click(tab);
  };
  await openRuns();
  await click(`main button[aria-label="Open run ${fixture.runId}"]`);
  await click(tab);
  // Changes load automatically when the tab becomes active and the run is not live.
  const tabs = await browser.execute(() => Array.from(
    document.querySelectorAll('main section[aria-label="Output"] [role="tab"]'),
    (tab) => tab.textContent.trim(),
  ));
  assert.deepEqual(tabs.slice(-2), ["Walkthrough", "Changes"]);

  const git = (directory, ...args) => command("git", ["-C", directory, ...args]);
  const commit = (directory, message, ...extra) => git(
    directory,
    "-c", "user.name=Desktop UI Test",
    "-c", "user.email=desktop-ui-test@example.invalid",
    "-c", "commit.gpgsign=false",
    "-c", "core.hooksPath=/dev/null",
    "commit", ...extra, "-m", message,
  );
  const paths = ["changes/a.txt", "changes/nested/b.txt", "changes/oversized.txt"];
  const original = Array.from({ length: 16 }, (_, index) => "Original line " + (index + 1));
  await text('main section[aria-label="Output"] [role="status"]', "No changes found.");

  mkdirSync(dirname(join(fixture.worktree, paths[1])), { recursive: true });
  writeFileSync(join(fixture.worktree, paths[1]), "Second selected file\n");
  git(fixture.worktree, "add", "--", paths[1]);
  commit(fixture.worktree, "Add nested file");

  writeFileSync(join(fixture.worktree, paths[0]), [
    original[0], "First selected file", "Extra line", ...original.slice(2, -1), "Last selected line",
  ].join("\n") + "\n");
  writeFileSync(join(fixture.worktree, paths[2]), "generated\n".repeat(5_001));
  git(fixture.worktree, "add", "--", paths[0], paths[2]);
  commit(fixture.worktree, "Changes fixture");
  await reloadChanges();
  const item = (path) => `main nav[aria-label="Changed files"] button[title="${path}"]`;
  const patch = (path) => `main section[aria-label="Changes in ${path}"] pre code`;
  await text(`${item(paths[0])} span`, "a.txt");
  await text(`${item(paths[1])} span`, "b.txt");
  assert.equal(await (await browser.$(item(paths[0]))).getAttribute("aria-current"), "true");
  const addedLine = (path) => patch(path) + ' :nth-child(1 of [data-diff-line="addition"]) > span:last-child';
  await text(addedLine(paths[0]), "First selected file");
  const rows = await browser.execute((selector) => Array.from(
    document.querySelectorAll(selector + ' [data-diff-line]'),
    (row) => ({
      kind: row.dataset.diffLine,
      cells: Array.from(row.children, (cell) => cell.textContent),
    }),
  ), patch(paths[0]));
  assert.equal(rows.filter((row) => row.kind === "hunk").length, 2);
  assert.deepEqual(rows.filter((row) => row.kind === "addition" || row.kind === "deletion").map((row) => row.cells), [
    ["2", "", "−", "Original line 2"],
    ["", "2", "+", "First selected file"],
    ["", "3", "+", "Extra line"],
    ["16", "", "−", "Original line 16"],
    ["", "17", "+", "Last selected line"],
  ]);
  assert.ok(rows.some((row) => row.kind === "context" && row.cells.join("|") === "3|4||Original line 3"));
  const totals = 'main section[aria-label="Changes in changes/a.txt"] [aria-label="Added lines: 3. Removed lines: 2."]';
  assert.equal(await (await browser.$(totals)).isDisplayed(), true);
  await browser.saveScreenshot(join(artifacts, "run-changes.png"));
  const section = `main section[aria-label="Changes in ${paths[0]}"]`;
  await browser.execute((selector) => {
    const row = Array.from(document.querySelectorAll(selector + ' [data-diff-line]')).find((candidate) =>
      ["context", "addition", "deletion"].includes(candidate.dataset.diffLine));
    row.children[0].dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true, button: 0 }));
  }, section);
  await browser.pause(100);
  await browser.execute(() => window.dispatchEvent(new MouseEvent("mouseup", { bubbles: true })));
  const thread = `${section} [role="group"]`;
  await browser.waitUntil(async () => (await browser.$(thread)).isExisting(), { timeout: 5_000 });
  assert.equal(await (await browser.$(thread)).isDisplayed(), true);
  assert.equal((await browser.$$(patch(paths[0]))).length > 0, true);
  const agents = await browser.execute((selector) => Array.from(
    document.querySelectorAll(selector + " select option"),
    (option) => option.value,
  ), thread);
  assert.deepEqual(agents, ["claude", "codex", "opencode", "pi"]);
  await browser.execute(() => window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
  await browser.waitUntil(async () => !(await (await browser.$(thread)).isExisting()), { timeout: 5_000 });
  assert.equal(await (await browser.$(thread)).isExisting(), false);

  // Right-clicking a changed file asks about the whole file and opens the thread above the diff.
  await browser.execute((selector) => {
    document.querySelector(selector).dispatchEvent(
      new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 120, clientY: 120 }));
  }, item(paths[0]));
  await browser.waitUntil(async () => (await browser.$$('[role="menu"] [role="menuitem"]')).length === 1,
    { timeout: 5_000 });
  await (await browser.$('[role="menu"] [role="menuitem"]')).click();
  await browser.waitUntil(async () => (await browser.$(thread)).isExisting(), { timeout: 5_000 });
  assert.equal(await browser.execute((selector) =>
    document.querySelector(selector).nextElementSibling?.matches("pre"), thread), true);
  assert.equal(await (await browser.$(`${thread} textarea`)).getValue(), "Explain this in a simple way.");
  await browser.execute(() => window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
  await browser.waitUntil(async () => !(await (await browser.$(thread)).isExisting()), { timeout: 5_000 });

  // Right-clicking selected diff text offers only the selection question; choosing it opens the thread.
  await browser.execute((selector) => {
    const text = Array.from(document.querySelectorAll(selector + " [data-diff-line]")).find((candidate) =>
      ["context", "addition", "deletion"].includes(candidate.dataset.diffLine)).lastElementChild;
    const range = document.createRange();
    range.selectNodeContents(text);
    window.getSelection().removeAllRanges();
    window.getSelection().addRange(range);
    text.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 200, clientY: 200 }));
  }, section);
  const menuItems = await browser.execute(() =>
    Array.from(document.querySelectorAll('[role="menu"] [role="menuitem"]'), (item) => item.textContent));
  assert.deepEqual(menuItems, ["Ask agent about selection"]);
  await (await browser.$('[role="menu"] [role="menuitem"]')).click();
  await browser.waitUntil(async () => (await browser.$(thread)).isExisting(), { timeout: 5_000 });
  assert.equal(await browser.$('[role="menu"]').isExisting(), false);
  await browser.execute(() => window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
  await browser.waitUntil(async () => !(await (await browser.$(thread)).isExisting()), { timeout: 5_000 });

  // Expand changes opens a full-screen dialog and Escape closes it.
  await click('//main//button[normalize-space(.)="Expand changes"]');
  const dialog = 'main [role="dialog"][aria-modal="true"]';
  await browser.waitUntil(async () => (await browser.$(dialog)).isExisting(), { timeout: 5_000 });
  assert.equal(await (await browser.$(`${dialog} section[aria-label="Changes in ${paths[0]}"]`)).isExisting(), true);
  await browser.execute(() => window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
  await browser.waitUntil(async () => !(await (await browser.$(dialog)).isExisting()), { timeout: 5_000 });
  assert.equal(await (await browser.$(dialog)).isExisting(), false);
  const folder = 'main nav[aria-label="Changed files"] button[title="nested"]';
  await click(folder);
  assert.equal(await (await browser.$(folder)).getAttribute("aria-expanded"), "false");
  assert.equal(await (await browser.$(item(paths[1]))).isDisplayed(), false);
  await click(folder);
  await text(`${item(paths[1])} span`, "b.txt");
  await click(item(paths[1]));
  assert.equal(await (await browser.$(item(paths[1]))).getAttribute("aria-current"), "true");
  await text(addedLine(paths[1]), "Second selected file");
  assert.equal(await browser.$(patch(paths[0])).isExisting(), false);
  await browser.execute((selector) => document.querySelector(selector).focus(), item(paths[0]));
  await browser.keys("Enter");
  assert.equal(await (await browser.$(item(paths[0]))).getAttribute("aria-current"), "true");
  await click(item(paths[2]));
  await text(`main section[aria-label="Changes in ${paths[2]}"] [role="status"]`, "Diff too large to display.");
  assert.equal(await browser.$(patch(paths[2])).isExisting(), false);
  await click(item(paths[0]));
  await text(addedLine(paths[0]), "First selected file");

  commit(fixture.worktree, "Empty changes fixture", "--allow-empty");
  git(fixture.repo, "merge", "--ff-only", fixture.branch);
  await reloadChanges();
  await text(addedLine(paths[0]), "First selected file");
  await text(`${item(paths[1])} span`, "b.txt");

  const otherRunId = "run-2026-11-01_12-01-00";
  const otherRunDirectory = join(fixture.projectLogs, fixture.branch, otherRunId);
  mkdirSync(otherRunDirectory);
  try {
    writeFileSync(join(otherRunDirectory, "stage_status.txt"), "implementation,FAILED\n");
    writeFileSync(join(otherRunDirectory, "01-implementation.log"), "Second prepared run.\n");
    await openRuns("2 runs");
    await click(`main button[aria-label="Open run ${otherRunId}"]`);
    await click(tab);
    await text(addedLine(paths[0]), "First selected file");
    await text(`${item(paths[1])} span`, "b.txt");
    await openRuns("2 runs");
    await click(`main button[aria-label="Open run ${fixture.runId}"]`);
    await text("main h1", fixture.runId);
  } finally {
    rmSync(otherRunDirectory, { recursive: true, force: true });
  }
}

export async function runNavigationChecks(t, browser, fixture, artifacts, command) {
  const { repoName, branch, runId, logText } = fixture;
  const navButton = (text) =>
    `//nav[@data-testid="main-nav"]//button[normalize-space(.)="${text}" and not(@data-testid="nav-global-config")]`;

  const taskTab = (name) =>
    `//main//*[@role="tablist" and @aria-label="Task source"]//button[normalize-space(.)="${name}"]`;
  const verificationLabel = '//main//label[normalize-space(.)="Skip verification"]';
  const verificationCheckbox = `${verificationLabel}/input[@type="checkbox"]`;
  const newRunModeTab = (name) =>
    `//main//*[@role="tablist" and @aria-label="Mode"]//button[normalize-space(.)="${name}"]`;
  const imagesPanel = 'main [role="region"][aria-label="Images"]';
  const imageRows = () => browser.$$(`${imagesPanel} input[placeholder="Path to your image"]`);
  const imageValues = async () => Promise.all([...(await imageRows())].map((row) => row.getValue()));

  async function visible(selector) {
    const element = await browser.$(selector);
    await element.waitForDisplayed({ timeout: 15_000 });
    return element;
  }

  async function text(selector, expected) {
    let actual;
    try {
      await browser.waitUntil(async () => {
        const element = await browser.$(selector);
        if (!await element.isDisplayed()) {
          actual = undefined;
          return false;
        }

        // WebKit's text endpoint returns empty text for some clipped labels.
        actual = await element.getProperty("innerText");
        return actual === expected;
      }, { timeout: 15_000, timeoutMsg: `Expected visible text: ${expected}` });
    } catch (error) {
      throw new Error(
        `Expected visible text ${JSON.stringify(expected)}; received ${JSON.stringify(actual)}`,
        { cause: error },
      );
    }
  }

  function mainHasText(expected) {
    return text(`//main//*[text()="${expected}"]`, expected);
  }

  async function click(selector) {
    const element = await visible(selector);
    await element.waitForClickable({ timeout: 15_000 });
    await element.click();
  }

  async function browseForImage(index, path) {
    await click(`${imagesPanel} button[aria-label="Browse for Image ${index + 1}"]`);
    const chooser = command("xdotool", ["search", "--sync", "--onlyvisible", "--name", "^Select images$"],
      { timeout: 10_000 }).trim();
    assert.match(chooser, /^\d+$/);
    command("xdotool", ["windowfocus", "--sync", chooser, "key", "--clearmodifiers", "ctrl+l", "ctrl+a"]);
    command("xdotool", ["type", "--clearmodifiers", path + " "]);
    // Allow GTK to resolve the typed path before activating Open.
    command("xdotool", ["sleep", "0.5", "key", "--clearmodifiers", "Return"]);
    await browser.waitUntil(async () => (await imageValues())[index] === path,
      { timeout: 15_000, timeoutMsg: "Expected the chosen path in the image row" });
  }

  async function openRepo() {
    const selector = `nav[data-testid="main-nav"] [data-sidebar-repo="${fixture.repo}"] > button`;
    await text(`${selector} span[title="${repoName}"]`, repoName);
    if (await (await browser.$(selector)).getAttribute("aria-expanded") !== "true") {
      await click(selector);
    }
  }

  async function openBranch() {
    await openRepo();
    const selector = `nav[data-testid="main-nav"] button[title="${branch}"]`;
    await visible(selector);
    if (await (await browser.$(selector)).getAttribute("aria-expanded") !== "true") {
      await click(selector);
    }
  }

  async function openRuns(expectedCount = "1 run") {
    await openBranch();
    await click(navButton("Runs"));
    await text("main h1", branch);
    await text("#runs-heading", expectedCount);
  }

  async function mode(name, description) {
    await text("main h1", "New run");
    await mainHasText(description);
    const tab = await visible(
      `//main//*[@role="tablist" and @aria-label="Mode"]` +
      `//button[@role="tab" and normalize-space(.)="${name}"]`,
    );
    assert.equal(await tab.getAttribute("aria-selected"), "true");
    await text("#config-preview-h", "software-factory.json preview");
  }

  async function screen(name, check, timeout = 60_000) {
    await t.test(name, { timeout }, async (screenContext) => {
      try {
        await check();
        const startingTheme = await browser.execute(() => document.documentElement.dataset.theme);
        for (const theme of ["light", "dark"]) {
          if (await browser.execute(() => document.documentElement.dataset.theme) !== theme) {
            await toggleThemeInSettings(browser);
          }
          await browser.waitUntil(async () =>
            await browser.execute(() => document.documentElement.dataset.theme) === theme,
            { timeout: 5_000 });
          await browser.saveScreenshot(join(artifacts,
            `${name.toLowerCase().replace(/[^a-z0-9]+/g, "-")}-${theme}.png`));
        }
        if (await browser.execute(() => document.documentElement.dataset.theme) !== startingTheme) {
          await toggleThemeInSettings(browser);
        }
        const alerts = await browser.$$("main [role=alert]");
        for (const alert of alerts) {
          assert.equal(await alert.isDisplayed(), false,
            `Unexpected screen error: ${await alert.getText()}`);
        }
      } catch (error) {
        const directory = join(artifacts, name.toLowerCase().replace(/[^a-z0-9]+/g, "-"));
        try {
          mkdirSync(directory, { recursive: true });
          const results = await Promise.allSettled([
            browser.saveScreenshot(join(directory, "failure.png")),
            browser.getPageSource().then((source) =>
              writeFileSync(join(directory, "failure.html"), source)),
          ]);
          screenContext.diagnostic(`Screen artifacts: ${directory}`);
          for (const result of results) {
            if (result.status === "rejected") {
              screenContext.diagnostic(`Could not capture diagnostic: ${result.reason}`);
            }
          }
        } catch (diagnosticError) {
          screenContext.diagnostic(`Could not create artifacts: ${diagnosticError}`);
        }
        throw error;
      }
    });
  }

  await t.test("Sidebar visibility", async () => {
    const sidebar = await visible("#main-sidebar");
    const toggleSelector = 'button[aria-controls="main-sidebar"]';
    const toggle = await visible(toggleSelector);
    assert.equal(await toggle.getAttribute("aria-expanded"), "true");
    await click(toggleSelector);
    await sidebar.waitForDisplayed({ reverse: true, timeout: 5_000 });
    assert.equal(await toggle.getAttribute("aria-expanded"), "false");
    await click(toggleSelector);
    await sidebar.waitForDisplayed({ timeout: 5_000 });
    assert.equal(await toggle.getAttribute("aria-expanded"), "true");
  });

  await t.test("Sidebar resize", async () => {
    const handleSelector = '[data-testid="sidebar-resize-handle"]';
    const toggleSelector = 'button[aria-controls="main-sidebar"]';
    const width = async () => Math.round(await browser.execute(
      () => document.getElementById("main-sidebar").getBoundingClientRect().width,
    ));
    // Clicking the handle does not focus it (pointerdown prevents default), so focus it like Tab would.
    const focusHandle = () => browser.execute((selector) => document.querySelector(selector).focus(), handleSelector);
    const waitForWidth = (expected) => browser.waitUntil(async () => (await width()) === expected, {
      timeout: 5_000,
      timeoutMsg: `Expected sidebar width ${expected}px`,
    });

    const handle = await visible(handleSelector);
    const defaultWidth = await width();

    await focusHandle();
    await browser.keys("ArrowRight");
    await waitForWidth(defaultWidth + 16);
    assert.equal(await handle.getAttribute("aria-valuenow"), String(defaultWidth + 16));

    await browser.keys("Enter");
    await waitForWidth(defaultWidth);

    await focusHandle();
    await browser.keys("End");
    await waitForWidth(480);
    await handle.doubleClick();
    await waitForWidth(defaultWidth);

    await click(toggleSelector);
    await browser.waitUntil(async () => !(await (await browser.$(handleSelector)).isExisting()), {
      timeout: 5_000,
      timeoutMsg: "Expected the resize handle to be removed while the sidebar is hidden",
    });
    await click(toggleSelector);
    await visible(handleSelector);

    // The width is session-only: a reload restores the default and nothing is persisted.
    await focusHandle();
    await browser.keys("End");
    await waitForWidth(480);
    await browser.refresh();
    await visible(handleSelector);
    assert.equal(await width(), defaultWidth);
    assert.equal(await browser.execute(() => window.localStorage.getItem("soft-factory.sidebarWidth")), null);
  });

  await screen("Home", async () => {
    await text("main h1", "Select a repository");
    await mainHasText(
      "Choose a repository from the sidebar to view its branches and runs.",
    );
    await text(`nav[data-testid="main-nav"] span[title="${repoName}"]`, repoName);
  });

  await screen("Add repository", async () => {
    await click(navButton("Add repository"));
    await text("main h1", "Add repository");
    await mainHasText(
      "Point Software Factory at a git repository on this machine.",
    );
  });

  await screen("Base image autocomplete", async () => {
    await openRepo();
    await click(navButton("Config"));
    await text('main header [role="status"]', "Saved");
    const configPath = join(fixture.repo, "software-factory.json");
    const original = readFileSync(configPath, "utf8");
    const input = await visible("#base-image");
    const popupStatus = "#base-image-suggestions + [role=status]";
    let images;
    try {
      const output = command("docker", ["images", "--format", "{{.Repository}}:{{.Tag}}"], { env: fixture.environment });
      images = [...new Set(output.split("\n").map((line) => line.trim())
        .filter((line) => line && !line.includes("<none>")))].sort();
    } catch {
      images = null;
    }

    async function saveBaseImage(expected) {
      await click('//main//header//button[normalize-space(.)="Save"]');
      await text('main header [role="status"]', "Saved");
      assert.equal(JSON.parse(readFileSync(configPath, "utf8")).agentSandbox.baseImage, expected);
    }

    try {
      await input.clearValue();
      await input.click();
      if (images?.length) {
        const expected = images[0];
        await input.setValue(expected.toUpperCase());
        await text("#base-image-suggestions-0", expected);
        await browser.keys(["ArrowDown", "Enter"]);
        assert.equal(await input.getValue(), expected);
        assert.equal(await input.getAttribute("aria-expanded"), "false");
        await saveBaseImage(expected);
      } else {
        await text(popupStatus, images
          ? "No matching local Docker images"
          : "Could not list local Docker images. Enter an image reference manually.");
      }

      const custom = "example.invalid/desktop-e2e/base-image:custom";
      await input.setValue(custom);
      await browser.keys("Tab");
      await saveBaseImage(custom);
    } finally {
      writeFileSync(configPath, original);
    }
    await click(navButton("New run"));
    await click(navButton("Config"));
    await text('main header [role="status"]', "Saved");
  });

  await screen("Clear autocomplete selections", async () => {
    const configPath = join(fixture.repo, "software-factory.json");
    const original = readFileSync(configPath, "utf8");
    const config = JSON.parse(original);
    config.agentSandbox.model = "saved-agent-model";
    config.agentSandbox.baseImage = "example.invalid/saved-image:latest";
    config.stages = { implementation: { model: "saved-stage-model" }, codeReview: { customSkill: "saved-skill" } };

    async function reloadConfig() {
      await click(navButton("New run"));
      await click(navButton("Config"));
      await text('main header [role="status"]', "Saved");
    }

    try {
      writeFileSync(configPath, JSON.stringify(config));
      await openRepo();
      await click(navButton("Config"));
      await reloadConfig();
      for (const id of ["default-model", "base-image", "implementation-model", "codeReview-skill"]) {
        const input = await visible(`#${id}`);
        const clear = await visible(`#${id}-clear`);
        await clear.waitForClickable({ timeout: 15_000 });
        await click(`label[for="${id}"]`);
        assert.equal(await browser.execute(() => document.activeElement.id), id);
        if (id === "default-model") {
          await browser.keys("Tab");
          assert.equal(await browser.execute(() => document.activeElement.id), `${id}-clear`);
          await browser.keys("Enter");
        } else {
          await clear.click();
        }
        assert.equal(await input.getValue(), "");
        assert.equal(await input.getAttribute("aria-expanded"), "false");
        assert.equal(await browser.execute(() => document.activeElement.id), id);
        assert.equal(await (await browser.$(`#${id}-clear`)).isExisting(), false);
      }
      await click('//main//header//button[normalize-space(.)="Save"]');
      await text('main header [role="status"]', "Saved");
      const saved = JSON.parse(readFileSync(configPath, "utf8"));
      assert.equal(saved.agentSandbox.model, undefined);
      assert.equal(saved.agentSandbox.baseImage, undefined);
      assert.equal(saved.stages.implementation.model, undefined);
      assert.equal(saved.stages.codeReview.customSkill, undefined);
    } finally {
      writeFileSync(configPath, original);
    }
    await reloadConfig();
  });

  await screen("Config", async () => {
    await openRepo();
    await click(navButton("Config"));
    await text("main h1", "Config");
    await text('//main//h2[normalize-space(.)="Agent defaults"]', "Agent defaults");
    await text('main header [role="status"]', "Saved");
    await runModelAutocompleteChecks(browser, fixture, artifacts);
    await runSkillAutocompleteChecks(browser, fixture, artifacts);
    await runCustomPromptChecks(browser, fixture, artifacts);
  }, 180_000);

  await screen("Global PR and push settings in Config", async () => {
    const configPath = join(fixture.repo, "software-factory.json");
    const original = readFileSync(configPath, "utf8");
    const config = JSON.parse(original);
    const { run, resume } = config.agentSandbox;
    const expected = {
      ...config.agentSandbox,
      push: true,
      pr: false,
      run: { filePrompt: run.filePrompt },
      resume: { branch: resume.branch },
    };
    Object.assign(run, { push: true, pr: true });
    Object.assign(resume, { push: true, pr: true });

    const status = 'main header [role="status"]';
    const saveButton = '//main//header//button[normalize-space(.)="Save"]';
    const flag = (name) => `//main//label[span[normalize-space(.)="${name}"]]`;
    const readSaved = () => JSON.parse(readFileSync(configPath, "utf8")).agentSandbox;

    try {
      unlinkSync(configPath);
      await openRepo();
      await click(navButton("New run"));
      await click(navButton("Config"));
      await text(status, "Not saved");
      await click(flag("push"));
      await click(flag("pr"));
      await click(saveButton);
      await text(status, "Saved");
      const created = readSaved();
      assert.equal(created.push, true);
      assert.equal(created.pr, true);
      assert.equal(created.run, undefined);
      assert.equal(created.resume, undefined);

      writeFileSync(configPath, JSON.stringify(config));
      await click(navButton("New run"));
      await click(navButton("Config"));
      await text(status, "Saved");
      await click(flag("push"));
      await click(flag("pr"));
      const preview = await visible('main aside[aria-labelledby="json-h"] pre');
      assert.deepEqual(JSON.parse(await preview.getProperty("textContent")).agentSandbox, expected);
      await click(saveButton);
      await text(status, "Saved");
      assert.deepEqual(readSaved(), expected);
      await click(navButton("New run"));
      await mainHasText("Pull request creation is off in this run’s configuration.");
    } finally {
      writeFileSync(configPath, original);
    }
  });

  await screen("Global factory profiles", async () => {
    const rootFile = join(fixture.repo, "software-factory.json");
    const original = readFileSync(rootFile, "utf8");
    const appData = join(fixture.environment.XDG_DATA_HOME, "com.ernesto.desktop-app");
    const registryFile = join(appData, "repos.json");
    const originalRegistry = readFileSync(registryFile, "utf8");
    const profilePath = join(appData, "factory-profiles", "global", "Profile for tests.json");
    const otherRepo = join(dirname(fixture.repo), "global-profile-other-repo");
    const picker = "#factory-profile-select";
    const globalConfig = '[data-testid="nav-global-config"]';
    const button = (label) => `//main//button[not(@role="tab") and normalize-space(.)="${label}"]`;
    const selectProfile = async (label) => {
      const element = await visible(picker);
      await browser.waitUntil(async () => await element.isEnabled() && (await element.getHTML()).includes(label), { timeout: 15_000 });
      await element.selectByVisibleText(label);
    };
    const nameDialog = async (title, name) => {
      const dialog = await visible("main dialog[open]");
      assert.equal(await dialog.$("h2").getText(), title);
      const input = await dialog.$("input");
      assert.equal(await browser.execute((element) => document.activeElement === element, input), true);
      await input.setValue(name);
      await dialog.$('button[type="submit"]').click();
      await dialog.waitForDisplayed({ reverse: true });
    };
    const deleteProfile = async (path) => {
      await click(button("Delete profile"));
      await click('//main//dialog[@open]//button[normalize-space(.)="Delete profile"]');
      await browser.waitUntil(() => !existsSync(path));
    };
    const readPreview = async () => JSON.parse(await (await visible("main pre code")).getProperty("textContent"));

    command("git", ["init", "--initial-branch=main", otherRepo]);
    const legacyPath = writeLegacyProfile(appData, fixture.repo, "Legacy-only profile", original);
    await browser.refresh();
    await click(globalConfig);
    await mainHasText("Create a profile to use it in any repository.");
    assert.equal(await (await visible(button("Save"))).isEnabled(), false);
    assert.equal(await (await visible(picker)).getValue(), "");
    assert.equal((await (await visible(picker)).getHTML()).includes("Legacy-only profile"), false);
    await click(button("+ New profile"));
    await nameDialog("New profile", " Quick review ");
    await text('main header [role="status"]', "Saved");
    assert.equal(await (await visible(picker)).getValue(), "Quick review");

    const effort = await visible('(//main//label[normalize-space(text())="Effort"]/select)[1]');
    const effortValue = await effort.getValue() === "high" ? "low" : "high";
    await effort.selectByAttribute("value", effortValue);
    await text('main header [role="status"]', "Unsaved changes");
    await click(button("Rename profile"));
    await nameDialog("Rename profile", "Profile for tests");
    await text('main header [role="status"]', "Unsaved changes");
    assert.equal(await effort.getValue(), effortValue);
    const editableReviewers = await visible('main input[placeholder="alice, bob"]');
    await editableReviewers.setValue("@invalid");
    assert.equal(await (await visible(button("Save"))).isEnabled(), false);
    await editableReviewers.setValue("alice");
    await (await visible("#codeReview-skill")).setValue("shared-review");
    await click(button("Save"));
    await mainHasText("Profile saved.");
    await browser.saveScreenshot(join(artifacts, "global-profile-editor.png"));

    const savedProfile = JSON.parse(readFileSync(profilePath, "utf8"));
    assert.equal(savedProfile.agentSandbox.effort, effortValue);
    assert.deepEqual(savedProfile.agentSandbox.run.reviewers, ["alice"]);
    assert.equal(savedProfile.stages.codeReview.customSkill, "shared-review");
    assert.equal(readFileSync(rootFile, "utf8"), original);
    // The installed CLI rejects this while loading the config, before creating run logs.
    savedProfile.audit = "invalid audit configuration";
    writeFileSync(profilePath, JSON.stringify(savedProfile));
    const beforeLaunch = readFileSync(profilePath, "utf8");

    await click(button("+ New profile"));
    await nameDialog("New profile", "Second profile");
    await text('main header [role="status"]', "Saved");

    await openBranch();
    await click(navButton("Config"));
    assert.equal(await browser.$(picker).isExisting(), false);
    await click(navButton("New run"));
    await browser.waitUntil(async () => await (await visible(picker)).getValue() === "/");
    assert.equal((await (await visible(picker)).getHTML()).includes("Legacy-only profile"), false);
    await selectProfile("Second profile");
    await selectProfile("Profile for tests");

    const reviewers = await visible('main input[placeholder="alice, bob"]');
    await browser.waitUntil(async () => await reviewers.getValue() === "alice");
    assert.equal(await reviewers.getProperty("readOnly"), true);
    for (const name of ["Continue", "Resume", "Run"]) {
      await click(newRunModeTab(name));
      assert.equal(await (await visible(picker)).getValue(), "Profile for tests");
    }

    const taskDraft = "Keep this task when switching profiles";
    const imageDraft = fileURLToPath(new URL("../src-tauri/icons/icon.png", import.meta.url));
    await click(taskTab("Task"));
    await (await visible('main textarea[placeholder="Describe what you want to implement…"]')).setValue(taskDraft);
    await click(taskTab("Images"));
    await browseForImage(0, imageDraft);
    await click(taskTab("File"));
    await (await visible('main input[placeholder="feature/my-task"]')).setValue("profile-input-check");
    await (await visible('main input[placeholder="Path to your task file"]')).setValue("task.txt");
    await click(verificationLabel);
    await selectProfile("Second profile");
    const runPreview = await readPreview();
    assert.deepEqual(runPreview.agentSandbox.run.filePrompt, ["task.txt"]);
    assert.equal(runPreview.agentSandbox.branch, "profile-input-check");
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), true);

    await click(newRunModeTab("Continue"));
    await click(verificationLabel);
    await selectProfile("Profile for tests");
    const continuePreview = await readPreview();
    assert.deepEqual(continuePreview.agentSandbox.run.filePrompt, ["task.txt"]);
    assert.equal(continuePreview.agentSandbox.resume.branch, branch);
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), true);

    await click(newRunModeTab("Resume"));
    await selectProfile("Second profile");
    assert.equal((await readPreview()).agentSandbox.resume.branch, branch);
    await click(newRunModeTab("Run"));
    const restoredRunPreview = await readPreview();
    assert.deepEqual(restoredRunPreview.agentSandbox.run.filePrompt, ["task.txt"]);
    assert.equal(restoredRunPreview.agentSandbox.branch, "profile-input-check");
    await click(taskTab("Task"));
    assert.equal((await readPreview()).agentSandbox.run.query, taskDraft);
    await click(taskTab("Images"));
    assert.deepEqual(await imageValues(), [imageDraft]);
    await click(`${imagesPanel} button[aria-label="Remove image 1"]`);
    await click(taskTab("File"));
    await selectProfile("Profile for tests");

    const extraButton = button("Run with another profile");
    const extraPicker = "#extra-factory-profile-select";
    await click(extraButton);
    assert.equal(await (await visible(extraButton)).isEnabled(), false);
    const extraHtml = await (await visible(extraPicker)).getHTML();
    assert.equal(extraHtml.includes(">Profile for tests<"), false);
    assert.equal(extraHtml.includes(">Second profile<"), true);
    assert.equal(extraHtml.includes(">Repository default<"), true);
    assert.equal(await (await visible(button("Start run"))).isEnabled(), false);
    await visible("#extra-profile-required");
    await (await visible(extraPicker)).selectByVisibleText("Second profile");
    await text("#extra-run-branch", "profile-input-check-second-profile");
    await (await visible(extraPicker)).selectByVisibleText("Repository default");
    await text("#extra-run-branch", "profile-input-check-repo-default");
    assert.equal(await (await visible(button("Start run"))).isEnabled(), true);
    assert.equal((await readPreview()).agentSandbox.branch, "profile-input-check");
    await browser.saveScreenshot(join(artifacts, "extra-profile-run.png"));
    for (const name of ["Continue", "Resume"]) {
      await click(newRunModeTab(name));
      assert.equal(await browser.$(extraPicker).isExisting(), false);
      assert.equal(await browser.$(extraButton).isExisting(), false);
    }
    await click(newRunModeTab("Run"));
    await text("#extra-run-branch", "profile-input-check-repo-default");
    await click('main button[aria-label="Remove extra profile"]');
    assert.equal(await browser.$(extraPicker).isExisting(), false);
    assert.equal(await (await visible(extraButton)).isEnabled(), true);

    await browser.saveScreenshot(join(artifacts, "global-profile-run.png"));
    await click(button("Start run"));
    await text("main h1", "Failed run");
    assert.equal(existsSync(join(fixture.projectLogs, "profile-input-check")), false);
    assert.equal(readFileSync(profilePath, "utf8"), beforeLaunch);
    assert.equal(readFileSync(rootFile, "utf8"), original);

    try {
      writeFileSync(registryFile, JSON.stringify([
        ...JSON.parse(originalRegistry), { name: "Second profile repo", path: otherRepo },
      ]));
      await browser.refresh();
      const group = `nav [data-sidebar-repo="${otherRepo}"]`;
      await click(`${group} > button`);
      await (await (await browser.$(group)).$('.//button[normalize-space(.)="New run"]')).click();
      await mainHasText("Choose a global profile before starting.");
      assert.equal(await (await visible(picker)).getValue(), "");
      assert.equal(await (await visible(button("Start run"))).isEnabled(), false);
      await selectProfile("Second profile");
      await selectProfile("Profile for tests");
      assert.equal(await (await visible(picker)).getValue(), "Profile for tests");
    } finally {
      writeFileSync(registryFile, originalRegistry);
      await browser.refresh();
    }

    await click(globalConfig);
    await selectProfile("Second profile");
    await deleteProfile(join(dirname(profilePath), "Second profile.json"));
    await openBranch();

    try {
      unlinkSync(rootFile);
      for (const name of ["Continue", "Resume"]) {
        await click(navButton(name));
        await mainHasText("Choose a global profile before starting.");
        assert.equal(await (await visible(picker)).getValue(), "");
        assert.equal(await (await visible(button(name))).isEnabled(), false);
        await selectProfile("Profile for tests");
        assert.equal((await readPreview()).agentSandbox.resume.branch, fixture.branch);
        if (name === "Resume") {
          await click(`//main//label[.//span[normalize-space(.)="${runId}"]]`);
          assert.equal(await (await visible(button("Resume"))).isEnabled(), true);
        }
      }
    } finally {
      writeFileSync(rootFile, original);
    }

    try {
      writeFileSync(rootFile, "{");
      await click(navButton("Continue"));
      await visible('//main//*[@role="alert" and contains(., "Invalid JSON")]');
      assert.equal(await (await visible(button("Continue"))).isEnabled(), false);
      writeFileSync(profilePath, "{");
      await selectProfile("Profile for tests");
      await browser.waitUntil(async () => (await browser.$$("main [role=alert]")).length === 2);
      assert.equal(await browser.$("main pre code").isExisting(), false);
      assert.equal(await (await visible(button("Continue"))).isEnabled(), false);
      writeFileSync(profilePath, beforeLaunch);
      await click('//main//*[@role="alert" and contains(., "Profile for tests.json")]//button');
      await visible("#config-preview-h");
      assert.equal(await (await visible(button("Continue"))).isEnabled(), true);
      writeFileSync(rootFile, original);
      await click('//main//*[@role="alert" and contains(., "software-factory.json")]//button');
      await browser.waitUntil(async () => (await browser.$$("main [role=alert]")).length === 0);
    } finally {
      writeFileSync(rootFile, original);
      writeFileSync(profilePath, beforeLaunch);
    }

    const profileDirectory = dirname(profilePath);
    const backupDirectory = profileDirectory + "-backup";
    renameSync(profileDirectory, backupDirectory);
    try {
      writeFileSync(profileDirectory, "");
      await click(navButton("Continue"));
      await visible('//main//*[@role="alert" and contains(., "Could not load profiles.")]');
      await visible("#config-preview-h");
      assert.equal(await (await visible(picker)).getValue(), "/");
      assert.equal(await (await visible(button("Continue"))).isEnabled(), true);
    } finally {
      rmSync(profileDirectory, { force: true });
      renameSync(backupDirectory, profileDirectory);
    }
    await click(button("Retry"));
    await (await browser.$('main option[value="Profile for tests"]')).waitForExist();

    await click(globalConfig);
    await selectProfile("Profile for tests");
    await deleteProfile(profilePath);
    await mainHasText("Create a profile to use it in any repository.");
    assert.equal(await (await visible(picker)).getValue(), "");
    assert.equal(readFileSync(rootFile, "utf8"), original);
    assert.equal(readFileSync(legacyPath, "utf8"), original);
  }, 120_000);

  await screen("Branch runs", async () => {
    await openRuns();
    await (await browser.$(`main button[aria-label="Open run ${runId}"]`)).waitForExist({ timeout: 15_000 });
    await text('main [role="rowgroup"] .board-time', "12:00");
    await text('main [role="rowgroup"] .flap-wide', "FAILED");
  });

  await screen("New run Run", async () => {
    await openRepo();
    await click(navButton("New run"));
    await mode("Run", "Full workflow: implement, review, classify risk, explain.");
    const branchInput = await visible('main input[placeholder="feature/my-task"]');
    const startButton = await visible('//main//button[normalize-space(.)="Start run"]');
    const initialPreview = JSON.parse(await (await visible("main pre code")).getText());
    assert.equal(initialPreview.agentSandbox.agent, "codex");
    assert.equal(initialPreview.agentSandbox.branch, undefined);
    assert.equal(initialPreview.agentSandbox.run.query, undefined);
    assert.equal(initialPreview.agentSandbox.run.filePrompt, undefined);
    assert.equal(await branchInput.getValue(), "");
    assert.equal(await startButton.isEnabled(), false);
    const taskInput = await visible('main textarea[placeholder="Describe what you want to implement…"]');
    assert.equal(await taskInput.getValue(), "");
    await branchInput.setValue(branch);
    assert.equal(await startButton.isEnabled(), false);
    await taskInput.setValue("Desktop navigation fixture task");
    const taskPreview = JSON.parse(await (await visible("main pre code")).getText());
    assert.equal(taskPreview.agentSandbox.run.query, "Desktop navigation fixture task");
    assert.equal(taskPreview.agentSandbox.run.filePrompt, undefined);
    assert.equal(await startButton.isEnabled(), true);
    await branchInput.click();
    await browser.keys(["Control", "a"]);
    await browser.keys("Backspace");
    assert.equal(await branchInput.getValue(), "");
    assert.equal(await startButton.isEnabled(), false);
    await branchInput.setValue("   ");
    assert.equal(await branchInput.getValue(), "   ");
    assert.equal(await startButton.isEnabled(), false);
    await branchInput.setValue(branch);
    assert.equal(await startButton.isEnabled(), true);

    await click(taskTab("File"));
    const blankFile = await visible('main input[placeholder="Path to your task file"]');
    assert.equal(await blankFile.getValue(), "");
    assert.equal(await startButton.isEnabled(), false);
    await blankFile.setValue("task.txt");
    await click('//main//button[normalize-space(.)="Add task file"]');
    const fileRows = await browser.$$('main input[placeholder="Path to your task file"]');
    await fileRows[1].setValue("context notes.md");
    await checkTaskFiles();

    const configPath = join(fixture.repo, "software-factory.json");
    const configBefore = readFileSync(configPath, "utf8");
    const previewBefore = await (await visible("main pre code")).getText();
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
    await click(verificationLabel);
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), true);
    assert.equal(await (await visible("main pre code")).getText(), previewBefore);
    assert.equal(readFileSync(configPath, "utf8"), configBefore);

    await click(newRunModeTab("Continue"));
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
    await click(verificationLabel);
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), true);

    await click(newRunModeTab("Resume"));
    assert.equal(await (await browser.$(verificationCheckbox)).isExisting(), false);
    await click(newRunModeTab("Continue"));
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
    await click(newRunModeTab("Run"));
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
    const taskTabs = await browser.$$('main [role="tablist"][aria-label="Task source"] [role="tab"]');
    assert.deepEqual(await Promise.all([...taskTabs].map((tab) => tab.getText())),
      ["Task", "File", "Folder", "Images", "Jira URL", "Trello URL", "GitHub Issue"]);

    const png = Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGPQCm8CAAGyAQRUxrVQAAAAAElFTkSuQmCC",
      "base64",
    );
    const imagePaths = ["design review.png", "second,reference.png"]
      .map((name) => join(fixture.repo, "..", name));
    for (const path of imagePaths) writeFileSync(path, png);

    await click(verificationLabel);
    await click(taskTab("Images"));
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), true);
    await click(verificationLabel);
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
    await visible(`${imagesPanel} input[placeholder="Path to your image"]`);
    assert.deepEqual(await imageValues(), [""]);
    for (const [index, path] of imagePaths.entries()) {
      if (index > 0) {
        await click('//main//*[@role="region" and @aria-label="Images"]//button[normalize-space(.)="Add image"]');
        assert.equal(await browser.execute((input) => document.activeElement === input, (await imageRows())[index]), true);
      }
      await browseForImage(index, path);
    }

    await click(taskTab("File"));
    await visible('main button[aria-label="Browse for Task file 1"]');
    await click(taskTab("Images"));
    assert.deepEqual(await imageValues(), imagePaths);
    await click(`${imagesPanel} button[aria-label="Remove image 1"]`);
    assert.deepEqual(await imageValues(), [imagePaths[1]]);
    assert.equal(await (await visible("main pre code")).getText(), previewBefore);
    assert.equal(readFileSync(configPath, "utf8"), configBefore);

    await click(newRunModeTab("Continue"));
    await visible(`${imagesPanel} input[placeholder="Path to your image"]`);
    assert.deepEqual(await imageValues(), [imagePaths[1]]);
    await click(newRunModeTab("Run"));
    await click(taskTab("File"));

    const reviewersInput = await visible('main input[placeholder="alice, bob"]');
    const preview = await visible('main pre code');
    const previewReviewers = async () => JSON.parse(await preview.getText()).agentSandbox.run?.reviewers;
    assert.equal(await reviewersInput.getValue(), "");
    assert.equal(await previewReviewers(), undefined);
    await mainHasText("Pull request creation is off in this run’s configuration.");
    await reviewersInput.setValue(" alice, , bob-2, ");
    assert.deepEqual(await previewReviewers(), ["alice", "bob-2"]);
    assert.equal(await startButton.isEnabled(), true);
    await reviewersInput.setValue("@alice, alice bob");
    await text("#pr-reviewers-error",
      "Use plain GitHub usernames for @alice, alice bob. Start each name with a letter or digit and use only letters, digits, or hyphens.");
    assert.equal(await startButton.isEnabled(), false);
    await browser.keys(["Control", "a"]);
    await browser.keys("Backspace");
    assert.equal(await (await browser.$("#pr-reviewers-error")).isExisting(), false);
    assert.equal(await previewReviewers(), undefined);
    assert.equal(await startButton.isEnabled(), true);

    await click(verificationLabel);
    await click(navButton("New run"));
    await visible("main pre code");
    assert.equal(await (await visible('main input[placeholder="feature/my-task"]')).getValue(), "");
    assert.equal(await (await visible('main textarea[placeholder="Describe what you want to implement…"]')).getValue(), "");
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
  });

  async function checkTaskFiles() {
    const sourceTab = (name) => `//main//*[@role="tablist" and @aria-label="Task source"]//button[normalize-space(.)="${name}"]`;
    const rows = () => browser.$$('main input[placeholder="Path to your task file"]');
    const files = async () => JSON.parse(await (await visible("main pre code")).getText()).agentSandbox.run?.filePrompt;
    const remove = (number) => click(`main button[aria-label="Remove task file ${number}"]`);
    const add = () => click('//main//button[normalize-space(.)="Add task file"]');
    const expectFocus = async (index) => {
      assert.equal(await browser.execute((input) => document.activeElement === input, (await rows())[index]), true);
    };

    await click(sourceTab("File"));
    assert.deepEqual(await Promise.all([...(await rows())].map((row) => row.getValue())), ["task.txt", "context notes.md"]);
    await add();
    assert.equal((await rows()).length, 3);
    await expectFocus(2);
    await (await rows())[2].setValue("task.txt");
    assert.deepEqual(await files(), ["task.txt", "context notes.md", "task.txt"]);
    await remove(2);
    await expectFocus(1);
    assert.deepEqual(await files(), ["task.txt", "task.txt"]);
    await (await rows())[1].setValue("  ");
    assert.deepEqual(await files(), ["task.txt"]);
    await click(sourceTab("Task"));
    await click(sourceTab("File"));
    assert.deepEqual(await Promise.all([...(await rows())].map((row) => row.getValue())), ["task.txt", "  "]);
    await remove(1);
    await remove(1);
    assert.equal((await rows()).length, 1);
    assert.equal(await (await rows())[0].getValue(), "");
    await expectFocus(0);
    assert.equal(await files(), undefined);
    await (await rows())[0].setValue("task.txt");
    await add();
    await (await rows())[1].setValue("context notes.md");
    assert.deepEqual(await files(), ["task.txt", "context notes.md"]);
    // Switching modes within this view must retain unsaved file values.
    await (await rows())[1].setValue("unsaved context.md");
    await click('//main//*[@role="tablist" and @aria-label="Mode"]//button[normalize-space(.)="Continue"]');
    assert.deepEqual(await files(), ["task.txt", "unsaved context.md"]);
    await click('//main//*[@role="tablist" and @aria-label="Mode"]//button[normalize-space(.)="Run"]');
    assert.deepEqual(await files(), ["task.txt", "unsaved context.md"]);
    await (await rows())[1].setValue("context notes.md");
  }

  await screen("New run Continue", async () => {
    await openRuns();
    await click(navButton("Continue"));
    await mode("Continue", "Rerun implementation and later stages on the existing resume.branch worktree.");
    assert.equal(await (await visible(verificationCheckbox)).isSelected(), false);
    await click(taskTab("Images"));
    await visible(imagesPanel);
    assert.deepEqual(await imageValues(), [""]);
    await click(taskTab("Task"));
    await checkTaskFiles();
    await click('//main//*[@role="tablist" and @aria-label="Mode"]//button[normalize-space(.)="Continue"]');
  });

  await screen("Jira Cloud credentials in Settings and New Run", async () => {
    const section = 'main section[aria-labelledby="jira-settings"]';
    const action = (label) =>
      '//main//section[@aria-labelledby="jira-settings"]//button[normalize-space(.)="' + label + '"]';
    const status = section + ' [role="status"]';
    const site = section + ' input[placeholder="https://your-team.atlassian.net"]';
    const email = section + ' input[type="email"]';
    const token = section + ' input[type="password"]';
    const issue = 'main input[placeholder="https://your-team.atlassian.net/browse/SF-142"]';
    const submit = '//main//button[not(@role) and normalize-space(.)="Continue"]';

    await openRuns();
    await click(navButton("Continue"));
    await click(taskTab("Jira URL"));
    const matching = "https://example.atlassian.net/browse/SF-123";
    await (await visible(issue)).setValue(matching);
    await (await visible(submit)).waitForEnabled({ timeout: 15_000 });

    await click('[data-testid="nav-settings"]');
    await text(status, "No Jira credentials are saved.");
    assert.equal(await (await visible(action("Save credentials"))).isEnabled(), false);
    await (await visible(site)).setValue("example.atlassian.net");
    await (await visible(email)).setValue("user@example.test");
    await (await visible(token)).setValue("test-jira-token");
    await click(action("Save credentials"));
    await text(section + ' [role="alert"]', "Enter a valid HTTPS Jira URL, an email, and an API token.");
    assert.equal(await (await visible(token)).getValue(), "test-jira-token");
    await (await visible(site)).setValue("https://example.atlassian.net/");
    await click(action("Save credentials"));
    await text(status, "Jira credentials are saved for https://example.atlassian.net.");
    assert.equal(await (await visible(token)).getValue(), "");

    await click('[data-testid="settings-back"]');
    await click(taskTab("Jira URL"));
    await (await visible(issue)).setValue(matching);
    await (await visible(submit)).waitForEnabled({ timeout: 15_000 });
    const preview = await (await visible("main pre code")).getText();
    assert.equal(JSON.parse(preview).jiraUrl, matching);
    assert.equal(preview.includes("test-jira-token"), false);
    assert.equal(preview.includes("user@example.test"), false);
    await (await visible(issue)).setValue("https://other.atlassian.net/browse/SF-123");
    await (await visible(submit)).waitForEnabled({ timeout: 15_000 });

    await click('[data-testid="nav-settings"]');
    await text(status, "Jira credentials are saved for https://example.atlassian.net.");
    await visible('main section[aria-labelledby="trello-settings"]');
    await visible('main section[aria-labelledby="github-issue-settings"]');
    await click(action("Clear credentials"));
    await text(status, "No Jira credentials are saved.");
    assert.equal(await (await visible(action("Clear credentials"))).isEnabled(), false);
    await click('[data-testid="settings-back"]');
  });

  await screen("Trello task and saved credentials", async () => {
    await openRuns();
    await click(navButton("Continue"));
    const submit = '//main//button[not(@role) and normalize-space(.)="Continue"]';
    const context = "main pre code";
    const url = "https://trello.com/c/Ab12Cd34";
    const urlField = `main input[placeholder="${url}"]`;
    const settings = 'main section[aria-labelledby="trello-settings"]';
    const action = (label) => `//main//button[normalize-space(.)="${label}"]`;
    const settingsAction = (label) =>
      '//main//section[@aria-labelledby="trello-settings"]//button[normalize-space(.)="' + label + '"]';
    const modeTab = (label) => `//main//*[@role="tablist" and @aria-label="Mode"]//button[normalize-space(.)="${label}"]`;
    const taskField = 'main textarea[placeholder="Describe what you want to implement…"]';
    const runSubmit = action("Start run");

    await click(taskTab("Task"));
    await (await visible(taskField)).setValue("Keep this draft");
    await click(taskTab("Trello URL"));
    await (await visible(urlField)).setValue(url);
    await text("#trello-launch-status", "Save your Trello API key and token in Settings before launching.");
    assert.equal(await (await visible(submit)).isEnabled(), false);
    const preview = JSON.parse(await (await visible(context)).getText());
    assert.equal(preview.trelloUrl, url);
    assert.equal(preview.agentSandbox.run?.query, undefined);
    assert.equal(preview.agentSandbox.run?.filePrompt, undefined);
    await click(taskTab("Task"));
    assert.equal(await (await visible(taskField)).getValue(), "Keep this draft");
    await click(taskTab("Trello URL"));
    assert.equal(await (await visible(urlField)).getValue(), url);
    await click(modeTab("Run"));
    await (await visible('main input[placeholder="feature/my-task"]')).setValue(branch);
    assert.equal(await (await visible(urlField)).getValue(), url);
    assert.equal(await (await visible(runSubmit)).isEnabled(), false);
    await click(modeTab("Continue"));
    await click(action("Open Settings"));
    await text(settings + ' [role="status"]', "Trello credentials are missing.");
    const fields = await browser.$$(settings + ' input[type="password"]');
    assert.equal(fields.length, 2);
    assert.equal(await fields[0].getValue(), "");
    assert.equal(await fields[1].getValue(), "");
    await fields[0].setValue("fake-key");
    assert.equal(await (await visible(settingsAction("Save credentials"))).isEnabled(), false);
    await fields[1].setValue("fake-token");
    await click(settingsAction("Save credentials"));
    await text(settings + ' [role="status"]', "Trello credentials are saved.");
    assert.equal(await fields[0].getValue(), "");
    assert.equal(await fields[1].getValue(), "");
    await click('[data-testid="settings-back"]');
    await click(taskTab("Trello URL"));
    assert.equal(await (await visible(submit)).isEnabled(), false);
    await (await visible(urlField)).setValue(url);
    await (await visible(submit)).waitForEnabled({ timeout: 15_000 });
    await click(taskTab("Jira URL"));
    assert.equal(await (await visible(submit)).isEnabled(), false);
    await click(taskTab("Task"));
    await (await visible(submit)).waitForEnabled({ timeout: 15_000 });
    const branchOnly = JSON.parse(await (await visible(context)).getText());
    assert.equal(branchOnly.agentSandbox.resume.branch, branch);
    assert.equal(branchOnly.agentSandbox.run?.query, undefined);
    assert.equal(branchOnly.agentSandbox.run?.filePrompt, undefined);
    assert.equal(branchOnly.trelloUrl, undefined);
    await click(taskTab("Trello URL"));
    await click(modeTab("Run"));
    await (await visible('main input[placeholder="feature/my-task"]')).setValue(branch);
    await (await visible(runSubmit)).waitForEnabled({ timeout: 15_000 });

    await click('[data-testid="nav-settings"]');
    await text(settings + ' [role="status"]', "Trello credentials are saved.");
    await click(settingsAction("Clear credentials"));
    await text(settings + ' [role="status"]', "Trello credentials are missing.");
    await click('[data-testid="settings-back"]');
  });

  await screen("GitHub issue task and optional token", async () => {
    const url = "https://github.com/owner/repo/issues/123";
    const field = 'main input[placeholder="https://github.com/owner/repo/issues/123"]';
    const settings = 'main section[aria-labelledby="github-issue-settings"]';
    const password = settings + ' input[type="password"]';
    const action = (label) => `//main//button[not(@role) and normalize-space(.)="${label}"]`;

    await click('[data-testid="nav-settings"]');
    await text(settings + ' [role="status"]', "No GitHub issue token is saved.");
    assert.equal(await (await visible(action("Save token"))).isEnabled(), false);
    assert.equal(await (await visible(action("Clear token"))).isEnabled(), false);
    await click('[data-testid="settings-back"]');

    await openRuns();
    await click(navButton("Continue"));
    await click(taskTab("GitHub Issue"));
    assert.equal(await (await visible(field)).getValue(), "");
    assert.equal(await (await visible(action("Continue"))).isEnabled(), false);
    for (const invalid of [
      "http://github.com/owner/repo/issues/123",
      "https://github.com/owner/repo/pull/123",
      "https://github.com.example.com/owner/repo/issues/123",
      "https://github.com/owner/repo/issues/0",
    ]) {
      await (await visible(field)).setValue(invalid);
      await visible("#github-issue-url-error");
      assert.equal(await (await visible(field)).getAttribute("aria-invalid"), "true");
      assert.equal(await (await visible(action("Continue"))).isEnabled(), false);
    }

    await (await visible(field)).setValue(url);
    await (await visible(action("Continue"))).waitForEnabled({ timeout: 15_000 });
    const preview = await (await visible("main pre code")).getText();
    assert.equal(preview.includes(url), false);
    assert.equal(JSON.parse(preview).agentSandbox.run?.query, undefined);
    assert.equal(JSON.parse(preview).agentSandbox.run?.filePrompt, undefined);

    await click(newRunModeTab("Run"));
    await (await visible('main input[placeholder="feature/my-task"]')).setValue(branch);
    await (await visible(action("Start run"))).waitForEnabled({ timeout: 15_000 });
    assert.equal(await (await visible(field)).getValue(), url);

    await click('[data-testid="nav-settings"]');
    for (const fake of ["fixture-first-token", "fixture-replacement-token"]) {
      await (await visible(password)).setValue(fake);
      await click(action("Save token"));
      await browser.waitUntil(async () => (await (await visible(password)).getValue()) === "");
      await text(settings + ' [role="status"]', "GitHub issue token is saved.");
    }
    await click('[data-testid="settings-back"]');
    await openRuns();
    await click(navButton("Continue"));
    await click(taskTab("GitHub Issue"));
    assert.equal(await (await visible(field)).getValue(), "");

    await click('[data-testid="nav-settings"]');
    await text(settings + ' [role="status"]', "GitHub issue token is saved.");
    assert.equal(await (await visible(password)).getValue(), "");
    await click(action("Clear token"));
    await text(settings + ' [role="status"]', "No GitHub issue token is saved.");
    await click('[data-testid="settings-back"]');
  });

  await t.test("Restore saved task sources", async () => {
    const configPath = join(fixture.repo, "software-factory.json");
    const original = readFileSync(configPath, "utf8");
    const config = JSON.parse(original);
    const url = "https://trello.com/c/Ab12Cd34";
    const selectedSource = 'main [role="tablist"][aria-label="Task source"] [aria-selected="true"]';
    const preview = async () => JSON.parse(await (await visible("main pre code")).getText());
    try {
      config.agentSandbox.run.query = "Legacy task";
      config.taskFolder = "task-folder";
      config.jiraUrl = "https://jira.example/ABC-1";
      config.trelloUrl = url;
      writeFileSync(configPath, JSON.stringify(config));
      await openRuns();
      await click(navButton("Continue"));
      await text(selectedSource, "Task");
      const task = await preview();
      assert.equal(task.agentSandbox.run.query, "Legacy task");
      assert.equal(task.agentSandbox.run.filePrompt, undefined);
      assert.equal(task.taskFolder, undefined);
      assert.equal(task.jiraUrl, undefined);
      assert.equal(task.trelloUrl, undefined);

      await click(taskTab("Trello URL"));
      assert.equal(await (await preview()).trelloUrl, url);
      await click(taskTab("Folder"));
      assert.equal(await (await preview()).taskFolder, "task-folder");
      await click(taskTab("Jira URL"));
      assert.equal(await (await preview()).jiraUrl, config.jiraUrl);
      await click(taskTab("File"));
      assert.deepEqual((await preview()).agentSandbox.run.filePrompt, ["task.txt", "context notes.md"]);

      delete config.agentSandbox.run.query;
      delete config.agentSandbox.run.filePrompt;
      delete config.taskFolder;
      delete config.jiraUrl;
      writeFileSync(configPath, JSON.stringify(config));
      await openRuns();
      await click(navButton("Continue"));
      await text(selectedSource, "Trello URL");
      assert.equal(await (await preview()).trelloUrl, url);
    } finally {
      writeFileSync(configPath, original);
      await openRuns();
    }
  });

  await t.test("Task file configuration schema", async () => {
    const configPath = join(fixture.repo, "software-factory.json");
    const original = readFileSync(configPath, "utf8");
    try {
      for (const filePrompt of [undefined, [], ["one.md"], ["one.md", "two.md"], "legacy.md", null, ["one.md", 42]]) {
        const config = JSON.parse(original);
        if (filePrompt === undefined) delete config.agentSandbox.run.filePrompt;
        else config.agentSandbox.run.filePrompt = filePrompt;
        writeFileSync(configPath, JSON.stringify(config));
        await openRuns();
        await click(navButton("Continue"));
        const valid = filePrompt === undefined || (Array.isArray(filePrompt) && filePrompt.every((path) => typeof path === "string"));
        if (valid) {
          const preview = await visible("main pre code");
          assert.deepEqual(JSON.parse(await preview.getText()).agentSandbox.run?.filePrompt,
            filePrompt?.length ? filePrompt : undefined);
          await click('//main//*[@role="tablist" and @aria-label="Task source"]//button[normalize-space(.)="File"]');
          assert.equal((await browser.$$('main input[placeholder="Path to your task file"]')).length,
            filePrompt?.length || 1);
        } else {
          await text('main [role="alert"] span', "agentSandbox.run.filePrompt must be a list of strings.");
          await visible('main [role="alert"] button');
          assert.equal(await (await visible('//main//button[not(@role) and normalize-space(.)="Continue"]')).isEnabled(), false);
        }
      }
    } finally {
      writeFileSync(configPath, original);
      await openRuns();
    }
  });

  await screen("New run Resume", async () => {
    await openBranch();
    await click(navButton("Resume"));
    await mode("Resume", "Pick up an interrupted run from its log folder.");
    assert.equal(await (await browser.$(taskTab("Images"))).isExisting(), false);
    assert.equal(await (await browser.$(taskTab("Trello URL"))).isExisting(), false);
    assert.equal(await (await browser.$(taskTab("GitHub Issue"))).isExisting(), false);
    await text("#rs-h", "Failed or interrupted runs");
    await text(`//main//label//span[text()="${runId}"]`, runId);
  });

  await screen("Run detail", async () => {
    await openRuns();
    await click(`main button[aria-label="Open run ${runId}"]`);
    await text("main h1", runId);
    await text(
      `//main//*[@role="region" and @aria-label="Contents of 01-implementation.log"]` +
      `//span[text()="${logText}"]`,
      logText,
    );
    await text('//main//button[span[normalize-space(.)="Implement"]]/span[2]', "Failed");
    assert.equal((await browser.$$('main [data-testid^="audit-"] button')).length, 0);
    const statusFile = join(fixture.projectLogs, branch, runId, "stage_status.txt");
    const originalStatuses = readFileSync(statusFile, "utf8");
    try {
      writeFileSync(statusFile, [
        "implementation,SUCCEEDED", "codeReview,SUCCEEDED", "securityReview,SUCCEEDED",
        "riskClassification,SUCCEEDED", "reviewChanges,SUCCEEDED", "",
      ].join("\n"));
      await browser.waitUntil(async () =>
        (await browser.$$('main [data-testid^="audit-"] button')).length === 3,
        { timeout: 15_000 });
      assert.equal(await (await browser.$('main button[aria-label="Audit Implement"]')).isEnabled(), true);
      assert.equal(await (await browser.$('main button[aria-label="Audit Code review"]')).isEnabled(), false);
      assert.equal(await (await browser.$('main button[aria-label="Audit Security review"]')).isEnabled(), false);
      assert.equal(await browser.$('main button button').isExisting(), false);
    } finally {
      writeFileSync(statusFile, originalStatuses);
    }
    await browser.waitUntil(async () =>
      (await browser.$$('main [data-testid^="audit-"] button')).length === 0,
      { timeout: 15_000 });
    await runStageTimingChecks(browser, fixture, artifacts, { text, openRuns, click });
    await runPullRequestChecks(browser, fixture, artifacts, { text, openRuns, click });
    await runWalkthroughChecks(browser, fixture, artifacts, { text, click });
  }, 120_000);
  await screen("Run log search", async () => {
    await runLogSearchChecks(browser, fixture, artifacts, { click, openRuns, text });
  });
  await screen("Run changes", async () => {
    await checkRunChanges(browser, fixture, artifacts, command, { openRuns, click, text });
  });
}
