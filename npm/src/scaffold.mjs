// Git-based scaffolder for new go-web-app projects. The Go entity
// generator in scripts/configure is unchanged; this creates whole projects.
import { execFile } from "node:child_process";
import { promises as fs } from "node:fs";
import path from "node:path";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);

export const OLD_MODULE = "go.lakubudavid.me/go-web-app";
export const DEFAULT_REPO = "https://github.com/lakubuDavid/go-web-app.git";

// Files that only exist for the car marketplace demo.
export const BARE_DELETE = [
  "internal/models/car.go",
  "internal/services/car.go",
  "internal/routes/car.go",
  "internal/routes/car_test.go",
  "internal/db/migrations/00001_cars.sql",
  "internal/db/migrations/00002_car_images.sql",
  "internal/db/migrations/00003_car_ownership.sql",
];

const BINARY_EXT = new Set([
  ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip",
  ".gz", ".woff", ".woff2", ".ttf", ".otf", ".eot", ".db", ".sqlite",
]);

export function assertValidProjectName(name) {
  if (!name || typeof name !== "string") throw new Error("project name is required");
  if (name !== path.basename(name) || name === "." || name === "..") {
    throw new Error(`invalid project name ${JSON.stringify(name)}: use a single directory name`);
  }
  if (!/^[a-z0-9][a-z0-9._-]*$/i.test(name)) {
    throw new Error(`invalid project name ${JSON.stringify(name)}: letters, digits, -, . and _ only`);
  }
  return name;
}

export function assertValidModule(mod) {
  if (!mod || !/^[\w.-]+(\/[\w.-]+)+$/.test(mod)) {
    throw new Error(`invalid Go module path ${JSON.stringify(mod)}: expected e.g. github.com/you/my-app`);
  }
  return mod;
}

// github.com/<gitUser>/<name> when a GitHub user is known, else github.com/<name>.
export function defaultModule(name, gitUser) {
  const user = (gitUser ?? "").trim().replace(/[^a-zA-Z0-9-]/g, "");
  return user ? `github.com/${user}/${name}` : `github.com/${name}`;
}

export function placeholderHTML(name) {
  return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>${name}</title>
  </head>
  <body>
    <main>
      <h1>${name}</h1>
      <p>Bare go-web-app template. Replace this page with your frontend,
      or remove the static server block in <code>cmd/api/main.go</code>.</p>
      <p>API docs: <a href="/docs">/docs</a></p>
    </main>
  </body>
</html>
`;
}

export const BARE_SEED = `-- No seed data in the bare template. Add rows here (see docs/).\n`;

// Exact-anchor rewrites: fail loudly if the template moved, instead of
// emitting a project that does not compile.
function removeExact(src, needle, where) {
  if (!src.includes(needle)) throw new Error(`bare template: anchor not found in ${where}: ${JSON.stringify(needle)}`);
  return src.replace(needle, "");
}

export function patchBareAppGo(src) {
  let out = src;
  out = removeExact(out, `\t"${OLD_MODULE}/internal/services"\n`, "internal/app/app.go");
  out = removeExact(out, "\tCarService *services.CarService\n", "internal/app/app.go");
  out = removeExact(out, "\ta.CarService = services.NewCarService(a.DB, a.Log)\n", "internal/app/app.go");
  return out;
}

export function patchBareMainGo(src) {
  let out = src;
  out = removeExact(out, `\t"${OLD_MODULE}/internal/routes"\n`, "cmd/api/main.go");
  out = removeExact(out, "\troutes.RegisterCarRoutes(a)\n", "cmd/api/main.go");
  return out;
}

async function writeIfChanged(file, content) {
  await fs.mkdir(path.dirname(file), { recursive: true });
  await fs.writeFile(file, content);
}

export async function stripBare(root, name) {
  for (const rel of BARE_DELETE) {
    await fs.rm(path.join(root, rel), { force: true });
  }
  // Web demo assets go, placeholder index.html stays so WithStaticServer works.
  const webDir = path.join(root, "web");
  await fs.rm(webDir, { recursive: true, force: true });
  await writeIfChanged(path.join(webDir, "index.html"), placeholderHTML(name));

  await writeIfChanged(
    path.join(root, "internal/app/app.go"),
    patchBareAppGo(await fs.readFile(path.join(root, "internal/app/app.go"), "utf8")),
  );
  await writeIfChanged(
    path.join(root, "cmd/api/main.go"),
    patchBareMainGo(await fs.readFile(path.join(root, "cmd/api/main.go"), "utf8")),
  );
  await writeIfChanged(path.join(root, "internal/db/seed.sql"), BARE_SEED);
  // Keep now-demo-less package dirs present for the entity scaffolder.
  for (const dir of ["internal/models", "internal/services", "internal/routes"]) {
    await writeIfChanged(path.join(root, dir, ".gitkeep"), "");
  }
}

export async function rewriteTree(root, from, to) {
  let changed = 0;
  async function walk(dir) {
    for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
      if (entry.name === ".git" || entry.name === "node_modules") continue;
      const file = path.join(dir, entry.name);
      if (entry.isDirectory()) { await walk(file); continue; }
      if (!entry.isFile() || BINARY_EXT.has(path.extname(entry.name).toLowerCase())) continue;
      const buf = await fs.readFile(file);
      if (buf.includes(0)) continue; // binary content despite extension
      const text = buf.toString("utf8");
      if (text.includes(from)) {
        await fs.writeFile(file, text.split(from).join(to));
        changed++;
      }
    }
  }
  await walk(root);
  return changed;
}

async function git(args, opts = {}) {
  const { stdout } = await execFileAsync("git", args, opts);
  return stdout.trim();
}

export async function gitHubUser() {
  for (const key of ["github.user"]) {
    try {
      const v = await git(["config", "--get", key]);
      if (v) return v;
    } catch { /* not configured */ }
  }
  return process.env.GITHUB_USER ?? "";
}

export async function scaffoldProject(opts, log = console) {
  const {
    name, module: mod, bare = false,
    repo = DEFAULT_REPO, ref = "", dir = ".",
    force = false, gitInit = true,
  } = opts;
  assertValidProjectName(name);
  assertValidModule(mod);

  const dest = path.resolve(dir, name);
  const existing = await fs.readdir(dest).catch(() => null);
  if (existing && existing.length > 0) {
    if (!force) throw new Error(`${dest} already exists and is not empty (use --force to overwrite)`);
    log.warn?.(`removing existing ${dest}`);
    await fs.rm(dest, { recursive: true, force: true });
  }

  log.info(`Cloning ${repo} -> ${dest}`);
  // Plain clone + optional checkout: .git is deleted anyway, so depth
  // buys nothing and --branch <sha> is unreliable across git versions.
  await git(["clone", "--quiet", repo, dest]);
  if (ref) await git(["-C", dest, "checkout", "--quiet", ref]);
  await fs.rm(path.join(dest, ".git"), { recursive: true, force: true });
  // Scaffolder packaging is not part of a generated project.
  await fs.rm(path.join(dest, "npm"), { recursive: true, force: true });

  if (bare) {
    log.info("Stripping car marketplace demo (--bare)");
    await stripBare(dest, name);
  }

  log.info(`Rewriting module ${OLD_MODULE} -> ${mod}`);
  await rewriteTree(dest, OLD_MODULE, mod);

  const envExample = path.join(dest, ".env.example");
  const env = await fs.readFile(envExample, "utf8").catch(() => "");
  if (env.includes("APP_NAME=car-listings")) {
    await fs.writeFile(envExample, env.replace("APP_NAME=car-listings", `APP_NAME=${name}`));
  }
  const readme = path.join(dest, "README.md");
  const md = await fs.readFile(readme, "utf8").catch(() => "");
  if (md.startsWith("# go-web-app")) {
    await fs.writeFile(readme, md.replace("# go-web-app", `# ${name}`, 1));
  }

  if (gitInit) {
    log.info("Initializing git repository");
    await git(["init", "--quiet", "-b", "main", dest]);
    let identifiable = true;
    try { await git(["-C", dest, "var", "GIT_AUTHOR_IDENT"]); } catch { identifiable = false; }
    if (identifiable) {
      await git(["-C", dest, "add", "-A"]);
      await git(["-C", dest, "commit", "--quiet", "-m", "chore: initial commit from go-web-app template"]);
    } else {
      log.warn?.("git user.name/email not set — skipping initial commit");
    }
  }
  return dest;
}
