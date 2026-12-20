import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { describe, test } from "node:test";
import { ensureEnvLocal, nextSteps, runPostInstall } from "../src/post-install.mjs";

async function tempProject() {
  const dir = await mkdtemp(path.join(os.tmpdir(), "create-go-web-app-post-"));
  await writeFile(path.join(dir, ".env.example"), "APP_NAME=demo\n");
  return dir;
}

function fakeLog() {
  const messages = [];
  return {
    messages,
    log: {
      info: (m) => messages.push(`info: ${m}`),
      warn: (m) => messages.push(`warn: ${m}`),
    },
  };
}

describe("post-install", () => {
  test("next steps include prepare-tools and bare skips seed", () => {
    const full = nextSteps("my-app").join("\n");
    assert.match(full, /mise run prepare-tools/);
    assert.match(full, /mise run db:seed/);
    assert.match(full, /mise run db:up/);
    assert.match(full, /mise run dev/);
    const bare = nextSteps("my-app", { bare: true }).join("\n");
    assert.doesNotMatch(bare, /db:seed/);
  });

  test("creates .env.local only when neither env file exists", async () => {
    const dir = await tempProject();
    try {
      assert.equal(await ensureEnvLocal(dir), true);
      assert.equal(await readFile(path.join(dir, ".env.local"), "utf8"), "APP_NAME=demo\n");
      assert.equal(await ensureEnvLocal(dir), false);
      await rm(path.join(dir, ".env.local"));
      await writeFile(path.join(dir, ".env"), "CUSTOM=1\n");
      assert.equal(await ensureEnvLocal(dir), false);
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });

  test("declining mise install skips all setup commands", async () => {
    const dir = await tempProject();
    try {
      const { log, messages } = fakeLog();
      const calls = [];
      const results = await runPostInstall({
        dest: dir,
        log,
        detect: async () => null,
        prompt: async () => false,
        run: async (...args) => { calls.push(args); },
        platform: "darwin",
      });
      assert.deepEqual(calls, []);
      assert.deepEqual(results, []);
      assert.ok(messages.some((m) => m.includes("Skipping mise setup")));
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });

  test("prompts install mise, dependencies, prepare-tools, hooks, db and seed", async () => {
    const dir = await tempProject();
    try {
      const { log } = fakeLog();
      const prompts = [];
      const calls = [];
      let installed = false;
      let detectCount = 0;
      const results = await runPostInstall({
        dest: dir,
        log,
        detect: async () => {
          detectCount++;
          return installed ? "/home/user/.local/bin/mise" : null;
        },
        install: async () => { installed = true; },
        prompt: async (message) => { prompts.push(message); return true; },
        run: async (cmd, args) => { calls.push([cmd, ...args]); },
        platform: "darwin",
      });
      assert.equal(installed, true);
      assert.ok(detectCount >= 2);
      assert.equal(prompts.length, 6);
      assert.deepEqual(calls, [
        ["/home/user/.local/bin/mise", "trust"],
        ["/home/user/.local/bin/mise", "install"],
        ["/home/user/.local/bin/mise", "run", "prepare-tools"],
        ["/home/user/.local/bin/mise", "run", "hooks"],
        ["/home/user/.local/bin/mise", "run", "db:up"],
        ["/home/user/.local/bin/mise", "run", "db:seed"],
      ]);
      assert.ok(results.every((r) => r.ok));
      assert.equal(await readFile(path.join(dir, ".env.local"), "utf8"), "APP_NAME=demo\n");
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });

  test("bare/no-git skips hooks and seed; failures warn but continue", async () => {
    const dir = await tempProject();
    try {
      const { log, messages } = fakeLog();
      const calls = [];
      const results = await runPostInstall({
        dest: dir,
        gitInit: false,
        bare: true,
        log,
        detect: async () => "mise",
        prompt: async () => true,
        run: async (cmd, args) => {
          calls.push([cmd, ...args]);
          if (args.includes("db:up")) throw new Error("database locked");
        },
      });
      assert.ok(!calls.some((c) => c.includes("hooks")));
      assert.ok(!calls.some((c) => c.includes("db:seed")));
      assert.ok(calls.some((c) => c.includes("prepare-tools")));
      assert.ok(results.some((r) => !r.ok && r.label === "db:up"));
      assert.ok(messages.some((m) => m.includes("database locked")));
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });

  test("windows without mise prints instructions and skips install", async () => {
    const dir = await tempProject();
    try {
      const { log, messages } = fakeLog();
      let prompted = false;
      const results = await runPostInstall({
        dest: dir,
        log,
        platform: "win32",
        detect: async () => null,
        prompt: async () => { prompted = true; return true; },
        run: async () => {},
      });
      assert.equal(prompted, false);
      assert.deepEqual(results, []);
      assert.ok(messages.some((m) => m.includes("https://mise.run")));
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });
});
