import assert from "node:assert/strict";
import { describe, test } from "node:test";
import {
  OLD_MODULE, assertValidModule, assertValidProjectName, defaultModule,
  patchBareAppGo, patchBareMainGo, placeholderHTML, BARE_DELETE,
} from "../src/scaffold.mjs";

describe("validation", () => {
  test("project names", () => {
    assert.equal(assertValidProjectName("my-app"), "my-app");
    assert.throws(() => assertValidProjectName("../evil"), /single directory/);
    assert.throws(() => assertValidProjectName("a/b"), /single directory/);
    assert.throws(() => assertValidProjectName(""), /required/);
    assert.throws(() => assertValidProjectName("has space"), /invalid/);
  });
  test("module paths", () => {
    assert.equal(assertValidModule("github.com/you/my-app"), "github.com/you/my-app");
    assert.throws(() => assertValidModule("my-app"), /invalid Go module/);
    assert.throws(() => assertValidModule(""), /invalid Go module/);
  });
  test("default module", () => {
    assert.equal(defaultModule("my-app", "octo-cat"), "github.com/octo-cat/my-app");
    assert.equal(defaultModule("my-app", ""), "github.com/my-app");
    assert.equal(defaultModule("my-app", "  weïrd user  "), "github.com/werduser/my-app");
  });
});

describe("bare patches", () => {
  const appGo = `import (
\t"${OLD_MODULE}/internal/services"
\t"${OLD_MODULE}/lib"
)
\tCarService *services.CarService
\ta.CarService = services.NewCarService(a.DB, a.Log)
`;
  const mainGo = `import (
\t"${OLD_MODULE}/internal/routes"
)
\troutes.RegisterCarRoutes(a)
`;

  test("removes car wiring", () => {
    const app = patchBareAppGo(appGo);
    assert.ok(!app.includes("CarService") && !app.includes("internal/services"));
    const main = patchBareMainGo(mainGo);
    assert.ok(!main.includes("RegisterCarRoutes") && !main.includes("internal/routes"));
  });
  test("fails loudly when an anchor moved", () => {
    assert.throws(() => patchBareAppGo("package app\n"), /anchor not found/);
    assert.throws(() => patchBareMainGo("package main\n"), /anchor not found/);
  });
  test("demo file list and placeholder", () => {
    assert.ok(BARE_DELETE.includes("internal/models/car.go"));
    assert.ok(BARE_DELETE.includes("internal/db/migrations/00001_cars.sql"));
    assert.match(placeholderHTML("my-app"), /<title>my-app<\/title>/);
    assert.match(placeholderHTML("my-app"), /href="\/docs"/);
  });
});
