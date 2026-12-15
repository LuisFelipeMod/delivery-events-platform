import assert from "node:assert/strict";
import test from "node:test";
import { menu, messages, resolveLocale } from "../src/i18n.ts";

test("matches regional variants in browser preference order", () => {
  assert.equal(resolveLocale(["pt-BR", "en-US"]), "pt-BR");
  assert.equal(resolveLocale(["fr", "PT-pt", "en"]), "pt-BR");
  assert.equal(resolveLocale(["en-GB", "pt-BR"]), "en-US");
  assert.equal(resolveLocale(["pt"]), "pt-BR");
});

test("falls back to English when no preferred language is supported", () => {
  assert.equal(resolveLocale(["es-AR", "fr"]), "en-US");
  assert.equal(resolveLocale([]), "en-US");
});

test("only a supported manual selection overrides the browser", () => {
  assert.equal(resolveLocale(["en"], "pt-BR"), "pt-BR");
  assert.equal(resolveLocale(["pt"], "en-US"), "en-US");
  assert.equal(resolveLocale(["pt"], "other"), "pt-BR");
});

test("the same drink keeps its API name in either locale", () => {
  assert.equal(messages["pt-BR"].menu.OJ, "Suco de laranja");
  assert.equal(messages["en-US"].menu.OJ, "Orange Juice");
  assert.equal(menu.OJ, "Orange Juice");
  assert.deepEqual(Object.keys(messages["pt-BR"].menu).sort(), Object.keys(menu).sort());
});
