import { execFile, spawn } from "node:child_process";
import { copyFile, access } from "node:fs/promises";
import { constants, existsSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);

async function isExecutable(file) {
  try {
    await access(file, constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

// Detect mise on PATH or in the directories used by common installers.
export async function detectMise(env = process.env) {
  try {
    await execFileAsync("mise", ["--version"], { env, timeout: 5000 });
    return "mise";
  } catch { /* not on PATH */ }

  const home = env.HOME || os.homedir();
  const candidates = [
    path.join(home, ".local", "bin", "mise"),
    path.join(home, ".local", "share", "mise", "bin", "mise"),
    "/opt/homebrew/bin/mise",
    "/usr/local/bin/mise",
  ];
  for (const candidate of candidates) {
    if (!(await isExecutable(candidate))) continue;
    try {
      await execFileAsync(candidate, ["--version"], { env, timeout: 5000 });
      return candidate;
    } catch { /* try next */ }
  }
  return null;
}

export async function runCommand(cmd, args, { cwd, log } = {}) {
  log?.info?.(`Running ${[cmd, ...args].join(" ")}`);
  await new Promise((resolve, reject) => {
    const child = spawn(cmd, args, { cwd, stdio: "inherit", env: process.env });
    child.on("error", reject);
    child.on("exit", (code, signal) => {
      if (code === 0) {
        resolve();
        return;
      }
      reject(new Error(`${cmd} exited with ${signal ? `signal ${signal}` : `code ${code}`}`));
    });
  });
}

export async function installMise({ log, run = runCommand, platform = process.platform } = {}) {
  if (platform === "win32") {
    throw new Error("automatic mise installation is not supported on Windows; see https://mise.run");
  }
  log?.info?.("Installing mise from https://mise.run");
  await run("sh", ["-c", "curl -fsSL https://mise.run | sh"], { log });
}

export async function ensureEnvLocal(dest) {
  const envLocal = path.join(dest, ".env.local");
  const env = path.join(dest, ".env");
  const example = path.join(dest, ".env.example");
  if (existsSync(envLocal) || existsSync(env) || !existsSync(example)) {
    return false;
  }
  await copyFile(example, envLocal);
  return true;
}

export function nextSteps(name, { bare = false } = {}) {
  const steps = [
    `  cd ${name}`,
    "  cp .env.example .env.local",
    "  mise install",
    "  mise run prepare-tools",
    "  mise run hooks",
    "  mise run db:up",
  ];
  if (!bare) {
    steps.push("  mise run db:seed");
  }
  steps.push("  mise run dev   # or: go run ./cmd/api");
  return steps;
}

// Interactive post-install helper. Dependencies are injectable for tests.
export async function runPostInstall({
  dest,
  gitInit = true,
  bare = false,
  log = console,
  prompt,
  run = runCommand,
  detect = detectMise,
  install = installMise,
  platform = process.platform,
} = {}) {
  const results = [];
  if (!dest) {
    return results;
  }
  const ask = async (message) => {
    if (!prompt) return false;
    return Boolean(await prompt(message, { type: "confirm", initial: false, cancel: "default" }));
  };
  const attempt = async (label, fn) => {
    try {
      await fn();
      results.push({ label, ok: true });
      return true;
    } catch (err) {
      const reason = err?.message || String(err);
      log?.warn?.(`${label} failed: ${reason}`);
      results.push({ label, ok: false, error: reason });
      return false;
    }
  };

  let mise = await detect();
  if (!mise) {
    if (platform === "win32") {
      log?.warn?.("mise is not installed. Install it from https://mise.run, then run the remaining steps manually.");
      return results;
    }
    if (!(await ask("mise is not installed. Install it with the official installer (https://mise.run)?"))) {
      log?.warn?.("Skipping mise setup; install mise and run the printed Next steps when ready.");
      return results;
    }
    if (!(await attempt("install mise", () => install({ log, run, platform })))) {
      return results;
    }
    mise = await detect();
    if (!mise) {
      log?.warn?.("mise was installed but is not on PATH yet; open a new shell and run the remaining steps.");
      return results;
    }
  }

  if (await ensureEnvLocal(dest).catch(() => false)) {
    log?.info?.("Created .env.local from .env.example");
  }

  if (await ask("Install project tools with `mise trust && mise install`?")) {
    await attempt("mise trust", () => run(mise, ["trust"], { cwd: dest, log }));
    await attempt("mise install", () => run(mise, ["install"], { cwd: dest, log }));
  }
  if (await ask("Build local dev tools with `mise run prepare-tools`?")) {
    await attempt("prepare-tools", () => run(mise, ["run", "prepare-tools"], { cwd: dest, log }));
  }
  if (gitInit && await ask("Install git hooks with `mise run hooks`?")) {
    await attempt("hooks", () => run(mise, ["run", "hooks"], { cwd: dest, log }));
  }
  if (await ask("Set up the local database with `mise run db:up`?")) {
    await attempt("db:up", () => run(mise, ["run", "db:up"], { cwd: dest, log }));
    if (!bare && await ask("Seed demo data with `mise run db:seed`?")) {
      await attempt("db:seed", () => run(mise, ["run", "db:seed"], { cwd: dest, log }));
    }
  }
  return results;
}
