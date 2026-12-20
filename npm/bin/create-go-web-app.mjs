#!/usr/bin/env node
import { defineCommand, runMain } from "citty";
import consola from "consola";
import { defaultModule, gitHubUser, scaffoldProject } from "../src/scaffold.mjs";
import { detectMise, nextSteps, runPostInstall } from "../src/post-install.mjs";
import pkg from "../package.json" with { type: "json" };

const main = defineCommand({
  meta: { name: "create-go-web-app", version: pkg.version, description: "Scaffold a new go-web-app project from git" },
  args: {
    name: { type: "positional", description: "Project directory name", required: false },
    bare: { type: "boolean", description: "Bare template: no car marketplace demo", default: false },
    module: { type: "string", description: "Go module path (default: github.com/<user>/<name>)", alias: "m" },
    repo: { type: "string", description: "Git repo to clone", default: "https://github.com/lakubuDavid/go-web-app.git" },
    ref: { type: "string", description: "Branch, tag or commit to check out" },
    dir: { type: "string", description: "Parent directory to create the project in", default: "." },
    force: { type: "boolean", description: "Overwrite a non-empty target directory", default: false },
    git: { type: "boolean", description: "git init + initial commit (use --no-git to skip)", default: true },
    yes: { type: "boolean", description: "Never prompt; use defaults and skip post-install setup", default: false, alias: "y" },
  },
  async run({ args }) {
    const interactive = process.stdin.isTTY && process.stdout.isTTY && !args.yes;
    let name = args.name;
    if (!name && interactive) {
      name = await consola.prompt("Project name?", { type: "text", placeholder: "my-app" });
    }
    if (!name) throw new Error("usage: create-go-web-app <name> [--bare] [--module github.com/you/my-app]");

    let mod = args.module;
    if (!mod) {
      const fallback = defaultModule(name, await gitHubUser());
      mod = interactive
        ? (await consola.prompt("Go module path?", { type: "text", default: fallback })) || fallback
        : fallback;
    }

    const dest = await scaffoldProject(
      { name, module: mod, bare: args.bare, repo: args.repo, ref: args.ref ?? "", dir: args.dir, force: args.force, gitInit: args.git },
      consola,
    );

    if (interactive) {
      await runPostInstall({
        dest,
        gitInit: args.git,
        bare: args.bare,
        log: consola,
        prompt: (message, options) => consola.prompt(message, options),
        detect: () => detectMise(),
      });
    }

    consola.box([
      `Created ${args.bare ? "bare " : ""}project in ${dest}`,
      "",
      `  module: ${mod}`,
      "",
      "Next:",
      ...nextSteps(name, { bare: args.bare }),
    ].join("\n"));
  },
});

runMain(main);
