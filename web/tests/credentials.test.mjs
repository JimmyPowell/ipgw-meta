import assert from "node:assert/strict";
import test from "node:test";
import {
  canAutoQuery,
  canShortenRetention,
  manualChoice,
  purposeOf,
  scheduleRequiresDeclaration,
  syncSource,
  verifiedLogin,
} from "../src/lib/credentials.ts";
import { recovery, ruleNeedsGrant, triggerResult } from "../src/lib/keepalive.ts";

const profile = (provider, purpose, keyring_sync = false) => ({
  name: "campus",
  credential: { provider },
  purpose,
  keyring_sync,
});

test("only an explicitly declared password with unattended access can preload data", () => {
  for (const provider of ["env", "file", "keyring", "prompt"]) {
    for (const purpose of [undefined, "unknown", "password", "key"]) {
      for (const desktop of [false, true]) {
        const p = profile(provider, purpose, desktop);
        const supported = provider === "env" || provider === "file" || (provider === "keyring" && desktop);
        assert.equal(syncSource(p), supported);
        assert.equal(canAutoQuery(p), supported && purpose === "password");
        assert.equal(canAutoQuery({ ...p, purpose_unavailable: true }), false);
      }
    }
  }
});

test("manual choice distinguishes temporary input, one-time consent and a conflicting method", () => {
  for (const method of ["key", "password"]) {
    assert.equal(manualChoice(profile("env", method), method), "stored");
    assert.equal(manualChoice(profile("keyring", "unknown"), method), "confirm");
    assert.equal(manualChoice(profile("file", method === "key" ? "password" : "key"), method), "mismatch");
    assert.equal(manualChoice(profile("prompt", method), method), "input");
    assert.equal(manualChoice({ ...profile("file", method), purpose_unavailable: true }, method), "input");
  }
  assert.equal(purposeOf(profile("env")), "unknown");
});

test("remembering a profile requires a verified new login for this username", () => {
  const status = { session: "online", username: "demo" };
  assert(verifiedLogin("logged_in", status, "demo"));
  for (const outcome of ["already_online", "failed", undefined])
    assert(!verifiedLogin(outcome, status, "demo"));
  assert(!verifiedLogin("logged_in", { ...status, session: "offline" }, "demo"));
  assert(!verifiedLogin("logged_in", status, "other"));
  assert(!verifiedLogin("logged_in", undefined, "demo"));
});

test("existing schedule can change interval without declaring a new purpose", () => {
  const active = { auto: true, profile: "campus" };
  const p = profile("env", "unknown");
  assert(!scheduleRequiresDeclaration(p, active));
  assert(scheduleRequiresDeclaration(p, { auto: false }));
  assert(scheduleRequiresDeclaration(p, { ...active, profile: "another" }));
  assert(scheduleRequiresDeclaration(p, { ...active, pause: "paused" }));
  assert(scheduleRequiresDeclaration(profile("keyring", "unknown", true), active));
  assert(!scheduleRequiresDeclaration(profile("keyring", "password", true), { auto: false }));
});

test("a desktop-only schedule cannot be widened from a different runtime", () => {
  assert(!canShortenRetention(undefined, 3));
  assert(!canShortenRetention(6, 12));
  assert(!canShortenRetention(6, 0));
  assert(canShortenRetention(6, 6));
  assert(canShortenRetention(6, 3));
  assert(canShortenRetention(0, 0));
  assert(canShortenRetention(0, 48));
});

test("a rule needs its own authorization when its actual target or switching consent changes", () => {
  const rule = {
    enabled: true,
    id: "rule",
    auto_switch: false,
    profile: "campus",
    bind_ip: "",
    interval_seconds: 60,
  };
  assert(ruleNeedsGrant(null, rule));
  assert(ruleNeedsGrant(rule, rule, "reauthorize"));
  assert(!ruleNeedsGrant(rule, { ...rule, name: "renamed", interval_seconds: 120 }));
  assert(ruleNeedsGrant(rule, { ...rule, profile: "" }));
  assert(ruleNeedsGrant(rule, { ...rule, bind_ip: "192.0.2.6" }));
  assert(ruleNeedsGrant(rule, { ...rule, auto_switch: true }));
  const item = { rule, state: "paused_auth_error", pause_reason: "keyring_temporary" };
  const snap = { rules: [item] };
  assert.match(recovery(item, snap), /钥匙串/);
  assert.match(triggerResult(snap), /已受理 0 条，受阻 1 条/);
});

test("suggested names are independent of the account", async () => {
  const {suggestProfileName}=await import("../src/lib/credentials.ts");
  assert.equal(suggestProfileName([]),"campus");
  assert.equal(suggestProfileName([{name:"campus"},{name:"campus-2"}]),"campus-3");
});
