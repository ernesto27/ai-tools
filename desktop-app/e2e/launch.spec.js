import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import {
  closeSync,
  mkdirSync,
  mkdtempSync,
  openSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { createConnection, createServer } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { Key, remote } from "webdriverio";
import { prepareNavigationFixture } from "./navigationFixture.js";
import { runNavigationChecks } from "./navigationChecks.js";
import { runScheduleChecks } from "./scheduleChecks.js";
import { runLanguageChecks } from "./languageChecks.js";
import { runDependencySetupChecks } from "./dependencySetupChecks.js";
import { runThemeChecks } from "./themeChecks.js";
import { runSidebarSearchChecks } from "./sidebarSearchChecks.js";
import { runWorktreeDeletionChecks } from "./worktreeDeletionChecks.js";
import { runDesktopUpdateChecks } from "./desktopUpdateChecks.js";
import { runRecoveryChecks } from "./runRecoveryChecks.js";

const testDirectory = dirname(fileURLToPath(import.meta.url));
const appDirectory = resolve(testDirectory, "..");

function command(executable, args, options = {}) {
  const result = spawnSync(executable, args, {
    cwd: appDirectory,
    encoding: "utf8",
    timeout: 30_000,
    ...options,
  });
  if (result.error || result.status !== 0) {
    throw new Error(
      `${executable} ${args.join(" ")} failed: ` +
      `${result.error?.message ?? `exit ${result.status}, signal ${result.signal ?? "none"}`}\n` +
      `${result.stderr ?? ""}`,
    );
  }
  return result.stdout;
}

async function requireFreePort(port) {
  await new Promise((resolvePort, reject) => {
    const server = createServer();
    server.once("error", (error) => {
      reject(new Error(`Port ${port} is unavailable; stop the other test/driver.`, { cause: error }));
    });
    server.listen(port, "127.0.0.1", () => server.close(resolvePort));
  });
}

async function portIsOpen(port) {
  return new Promise((resolvePort) => {
    const socket = createConnection({ host: "127.0.0.1", port });
    const finish = (open) => {
      socket.destroy();
      resolvePort(open);
    };
    socket.setTimeout(200);
    socket.once("connect", () => finish(true));
    socket.once("error", () => finish(false));
    socket.once("timeout", () => finish(false));
  });
}

function signalGroup(child, signal) {
  if (!child?.pid) return;
  try {
    process.kill(-child.pid, signal);
  } catch (error) {
    if (error.code !== "ESRCH") throw error;
  }
}

function startDriver(environment, logPath, port, nativePort) {
  const log = openSync(logPath, "a");
  let child;
  let startupError;
  try {
    child = spawn("tauri-driver", ["--port", String(port), "--native-port", String(nativePort)], {
      cwd: appDirectory,
      env: environment,
      detached: true,
      stdio: ["ignore", log, log],
    });
    child.on("error", (error) => { startupError = error; });
  } finally {
    closeSync(log);
  }

  return {
    child,
    async connect() {
      const deadline = Date.now() + 10_000;
      while (!(await portIsOpen(port)) || !(await portIsOpen(nativePort))) {
        if (startupError) throw startupError;
        if (child.exitCode !== null || child.signalCode !== null) {
          throw new Error(`tauri-driver exited before startup; inspect ${logPath}`);
        }
        if (Date.now() >= deadline) throw new Error(`tauri-driver startup timed out; inspect ${logPath}`);
        await delay(100);
      }
      return remote({
        hostname: "127.0.0.1",
        port,
        path: "/",
        logLevel: "error",
        connectionRetryCount: 0,
        connectionRetryTimeout: 30_000,
        capabilities: {
          "tauri:options": {
            application: join(appDirectory, "src-tauri", "target", "debug", "desktop-app"),
          },
        },
      });
    },
  };
}

let desktopBuilt = false;

function buildDesktop() {
  if (desktopBuilt) return;
  command("npm", ["run", "tauri", "--", "build", "--debug", "--no-bundle"], {
    timeout: 600_000,
    stdio: "inherit",
    env: { ...process.env, CARGO_TARGET_DIR: join(appDirectory, "src-tauri", "target") },
  });
  desktopBuilt = true;
}

test("desktop screens navigation", { timeout: 1_200_000 }, async (t) => {
  let fixture;
  let projectLogs;
  let driver;
  let browser;
  let artifacts;

  t.after(async () => {
    const failures = [];
    if (browser) {
      try {
        await browser.deleteSession();
      } catch (error) {
        failures.push(error);
      }
    }
    try {
      signalGroup(driver, "SIGTERM");
      if (driver?.pid) {
        await delay(500);
        signalGroup(driver, "SIGKILL");
      }
    } catch (error) {
      failures.push(error);
    }
    try {
      if (projectLogs) rmSync(projectLogs, { recursive: true, force: true });
    } catch (error) {
      failures.push(error);
    }
    try {
      if (fixture) rmSync(fixture, { recursive: true, force: true });
    } catch (error) {
      failures.push(error);
    }
    if (failures.length) throw new AggregateError(failures, "Desktop test cleanup failed");
  });

  try {
    assert.equal(process.platform, "linux", "Desktop tests currently support Linux only.");
    const [major, minor] = process.versions.node.split(".").map(Number);
    assert.ok(major > 22 || (major === 22 && minor >= 19), "Use Node 22.19 or newer.");
    assert.ok(process.env.DISPLAY, "An X11 DISPLAY is required. Try: xvfb-run -a npm run test:desktop");

    for (const executable of ["git", "software-factory", "agent-sandbox", "tauri-driver", "WebKitWebDriver"]) {
      command(executable, ["--help"]);
    }
    command("xdotool", ["--version"]);
    await requireFreePort(4444);
    await requireFreePort(4445);

    buildDesktop();

    fixture = mkdtempSync(join(tmpdir(), "soft-factory-desktop-e2e-"));
    t.diagnostic(`Temporary desktop test fixture: ${fixture}`);
    const navigationFixture = prepareNavigationFixture(fixture, command);
    projectLogs = navigationFixture.projectLogs;
    const environment = { ...navigationFixture.environment, GTK_USE_PORTAL: "0" };
    t.diagnostic(`Temporary project run logs: ${projectLogs}`);

    mkdirSync(join(testDirectory, "artifacts"), { recursive: true });
    artifacts = mkdtempSync(join(testDirectory, "artifacts", "launch-"));
    t.diagnostic(`Desktop test artifacts: ${artifacts}`);
    const navigationDriver = startDriver(environment, join(artifacts, "driver.log"), 4444, 4445);
    driver = navigationDriver.child;
    t.diagnostic(`Desktop test driver process group: ${driver.pid}`);
    browser = await navigationDriver.connect();
    await browser.execute(() => localStorage.removeItem("soft-factory.language"));
    await browser.refresh();
    await runDependencySetupChecks(browser);
    await t.test("Debug binary cannot offer or install production updates", async () => {
      await runDesktopUpdateChecks(browser);
    });
    await runThemeChecks(browser, artifacts);
    await runNavigationChecks(t, browser, navigationFixture, artifacts, command);
    await runRecoveryChecks(t, browser, navigationFixture, artifacts, command);
    await runLanguageChecks(browser, navigationFixture, artifacts);
    await t.test("Sidebar repository and branch search", { timeout: 120_000 }, async (searchContext) => {
      try {
        await runSidebarSearchChecks(browser, navigationFixture, artifacts, command);
      } catch (error) {
        const directory = join(artifacts, "sidebar-search");
        try {
          mkdirSync(directory, { recursive: true });
          const results = await Promise.allSettled([
            browser.saveScreenshot(join(directory, "failure.png")),
            browser.getPageSource().then((source) =>
              writeFileSync(join(directory, "failure.html"), source)),
          ]);
          searchContext.diagnostic(`Sidebar search artifacts: ${directory}`);
          for (const result of results) {
            if (result.status === "rejected") {
              searchContext.diagnostic(`Could not capture diagnostic: ${result.reason}`);
            }
          }
        } catch (diagnosticError) {
          searchContext.diagnostic(`Could not create artifacts: ${diagnosticError}`);
        }
        throw error;
      }
    });
    await t.test("Delete a sandbox worktree from the sidebar", { timeout: 120_000 }, async () => {
      await runWorktreeDeletionChecks(browser, navigationFixture, artifacts, command);
    });
    await t.test("Add and remove a saved repository", async () => {
      const repoName = "new-repository";
      const repoPath = join(dirname(navigationFixture.repo), repoName);
      command("git", ["init", "--initial-branch=main", repoPath]);

      const openAddRepo = await browser.$('//nav//button[normalize-space(.)="Add repository"]');
      await openAddRepo.waitForClickable({ timeout: 15_000 });
      await openAddRepo.click();
      const browse = await browser.$('//main//button[normalize-space(.)="Browse"]');
      await browse.waitForClickable({ timeout: 15_000 });
      await browse.click();

      // WebDriver operates the WebView. The folder chooser is a native GTK window.
      const chooser = command("xdotool", ["search", "--sync", "--onlyvisible", "--name", "^Select Folder$"],
        { timeout: 10_000 }).trim();
      assert.match(chooser, /^\d+$/, "Expected one visible folder chooser");
      // An empty Recent view can keep Open disabled. Start from the home directory.
      command("xdotool", ["windowfocus", "--sync", chooser, "key", "--clearmodifiers", "alt+Home"]);
      command("xdotool", ["key", "--clearmodifiers", "ctrl+l", "ctrl+a"]);
      // The trailing space stops GTK path completion. GTK strips it on submit.
      command("xdotool", ["type", "--clearmodifiers", `${repoPath} `]);
      command("xdotool", ["key", "--clearmodifiers", "Return"]);

      const folder = await browser.$("#folder");
      await browser.waitUntil(async () => (await folder.getValue()) !== "", {
        timeout: 15_000,
        timeoutMsg: "Expected the folder picker to return a path",
      });
      assert.equal(await folder.getValue(), repoPath);

      const addRepo = await browser.$('//main//button[normalize-space(.)="Add repository"]');
      await addRepo.waitForClickable({ timeout: 15_000 });
      await addRepo.click();

      await browser.waitUntil(async () => await browser.execute(() =>
        document.querySelector("main h1")?.textContent === "Config"),
      { timeout: 15_000, timeoutMsg: "Expected Config to open after adding the repository" });
      const repository = await browser.$('//main//header//h1[normalize-space(.)="Config"]/preceding-sibling::span[1]');
      assert.equal(await repository.getProperty("innerText"), `${repoName} · ${repoPath}`);

      const repoRow = () => browser.$(`#main-sidebar [data-sidebar-repo="${repoPath}"] > button`);
      const dialog = () => browser.$('dialog[open]');
      const menuAction = () => browser.$('//button[@role="menuitem" and normalize-space(.)="Delete"]');
      const dialogButton = (label) => browser.$(`//dialog[@open]//button[normalize-space(.)="${label}"]`);
      async function openRemovalDialog() {
        await (await repoRow()).click({ button: "right" });
        await (await menuAction()).click();
        await (await dialog()).waitForDisplayed({ timeout: 15_000 });
      }

      await (await repoRow()).click();
      await browser.keys([Key.Shift, Key.F10]);
      await (await menuAction()).waitForDisplayed({ timeout: 15_000 });
      await browser.keys(Key.Escape);
      await (await menuAction()).waitForExist({ reverse: true, timeout: 15_000 });
      assert.equal(await browser.execute(() =>
        document.activeElement?.parentElement?.getAttribute("data-sidebar-repo")), repoPath);

      await openRemovalDialog();
      assert.match(await (await dialog()).getText(), /remove "new-repository" from your saved repositories/);
      assert.equal(await browser.execute(() => document.activeElement?.textContent?.trim()), "Cancel");
      await browser.saveScreenshot(join(artifacts, "remove-repository-confirmation.png"));
      await (await dialogButton("Cancel")).click();
      await (await dialog()).waitForExist({ reverse: true, timeout: 15_000 });
      assert.ok(await (await repoRow()).isExisting());

      await openRemovalDialog();
      await (await dialogButton("Remove repository")).click();
      await (await repoRow()).waitForExist({ reverse: true, timeout: 15_000 });
      await (await dialog()).waitForExist({ reverse: true, timeout: 15_000 });
      assert.equal(await (await browser.$("main h1")).getText(), "Select a repository");
      assert.equal(command("git", ["-C", repoPath, "rev-parse", "--is-inside-work-tree"]).trim(), "true");
    });
  } catch (error) {
    if (browser && artifacts) {
      const results = await Promise.allSettled([
        browser.saveScreenshot(join(artifacts, "failure.png")),
        browser.getPageSource().then((source) => writeFileSync(join(artifacts, "failure.html"), source)),
      ]);
      for (const result of results) {
        if (result.status === "rejected") t.diagnostic(`Could not capture diagnostic: ${result.reason}`);
      }
    }
    throw error;
  }
});

test("repository schedules list and forms", { timeout: 900_000 }, async (t) => {
  assert.ok(process.env.DISPLAY, "An X11 DISPLAY is required. Try: xvfb-run -a npm run test:desktop");
  const schedulerHelp = command("software-factory", ["scheduled-task", "edit", "--help"]);
  assert.match(schedulerHelp, /--default-config/, "Use Software Factory with scheduled profile support");
  command("xdotool", ["--version"]);
  await requireFreePort(4444);
  await requireFreePort(4445);
  buildDesktop();

  const home = realpathSync(mkdtempSync(join(tmpdir(), "soft-factory-schedules-e2e-")));
  let driver;
  let browser;
  t.after(async () => {
    try {
      await browser?.deleteSession();
    } finally {
      try {
        signalGroup(driver, "SIGTERM");
        if (driver?.pid) {
          await delay(500);
          signalGroup(driver, "SIGKILL");
        }
      } finally {
        rmSync(home, { recursive: true, force: true });
      }
    }
  });

  const repoName = "schedule-repository";
  const repo = join(home, repoName);
  const data = join(home, "data");
  const binaries = join(home, "bin");
  command("git", ["init", "--initial-branch=main", repo]);
  writeFileSync(join(repo, "task.txt"), "Prepared schedule prompt.\n");
  writeFileSync(join(repo, "context notes.md"), "Prepared legacy prompt.\n");
  mkdirSync(join(data, "com.ernesto.desktop-app"), { recursive: true });
  mkdirSync(binaries);
  // Run the real CLI with no crontab on PATH, even if a form regression submits.
  for (const executable of ["tauri-driver", "WebKitWebDriver", "software-factory", "agent-sandbox", "git"]) {
    const binary = command("sh", ["-c", 'command -v "$1"', "find-test-binary", executable]).trim();
    symlinkSync(resolve(binary), join(binaries, executable));
  }
  // GTK's Glycin image loaders use bubblewrap on newer distributions.
  const bubblewrap = spawnSync("sh", ["-c", "command -v bwrap"], { encoding: "utf8" });
  if (bubblewrap.status === 0) {
    symlinkSync(resolve(bubblewrap.stdout.trim()), join(binaries, "bwrap"));
  }
  const environment = {
    ...process.env,
    PATH: binaries,
    HOME: home,
    XDG_CONFIG_HOME: join(home, "config"),
    XDG_DATA_HOME: data,
    XDG_CACHE_HOME: join(home, "cache"),
    GDK_BACKEND: "x11",
    GTK_USE_PORTAL: "0",
  };

  mkdirSync(join(testDirectory, "artifacts"), { recursive: true });
  const artifacts = mkdtempSync(join(testDirectory, "artifacts", "schedules-"));
  t.diagnostic(`Schedules test artifacts: ${artifacts}`);
  const schedulesDriver = startDriver(environment, join(artifacts, "driver.log"), 4444, 4445);
  driver = schedulesDriver.child;
  browser = await schedulesDriver.connect();
  try {
    await runScheduleChecks(browser, { repo, repoName, environment }, command, artifacts);
  } catch (error) {
    await Promise.allSettled([
      browser.saveScreenshot(join(artifacts, "failure.png")),
      browser.getPageSource().then((source) => writeFileSync(join(artifacts, "failure.html"), source)),
    ]);
    throw error;
  }
});
