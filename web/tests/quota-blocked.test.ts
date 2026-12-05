import assert from "node:assert/strict";
import { test } from "node:test";
import { quotaBlocked } from "../src/shared/quota.ts";

// Protects quota.md "Blocked windows".
const H = 60 * 60 * 1000;
const w = (family: string | undefined, usedPercent: number, hours: number | null) => ({
  family,
  usedPercent,
  periodMs: hours === null ? null : hours * H,
});

test("exhausted weekly blocks 5h with quota left", () => {
  assert.deepEqual(quotaBlocked([w(undefined, 40, 5), w(undefined, 100, 168)]), [true, false]);
});

test("exhausted monthly blocks weekly and 5h", () => {
  assert.deepEqual(quotaBlocked([w(undefined, 10, 5), w(undefined, 60, 168), w(undefined, 100, 720)]), [true, true, false]);
});

test("exhausted windows are never blocked and an exhausted 5h blocks nothing", () => {
  assert.deepEqual(quotaBlocked([w(undefined, 100, 5), w(undefined, 100, 168)]), [false, false]);
  assert.deepEqual(quotaBlocked([w(undefined, 100, 5), w(undefined, 70, 168)]), [false, false]);
});

test("equal and unknown periods do not block", () => {
  assert.deepEqual(quotaBlocked([w(undefined, 100, 168), w(undefined, 30, 168)]), [false, false]);
  assert.deepEqual(quotaBlocked([w(undefined, 100, null), w(undefined, 20, 5), w(undefined, 20, null), w(undefined, 100, 168)]), [false, true, false, false]);
});

test("groups are isolated by family", () => {
  assert.deepEqual(
    quotaBlocked([w("Gemini", 30, 5), w("Gemini", 100, 168), w("Claude", 30, 5), w("Claude", 50, 168)]),
    [true, false, false, false],
  );
  assert.deepEqual(quotaBlocked([w(undefined, 100, 168), w("Opus", 20, 5)]), [false, false]);
});

test("windows rounding to 100% used block shorter windows", () => {
  assert.deepEqual(quotaBlocked([w(undefined, 40, 5), w(undefined, 99.8796, 168)]), [true, false]);
  assert.deepEqual(quotaBlocked([w(undefined, 40, 5), w(undefined, 99.5, 168)]), [true, false]);
  assert.deepEqual(quotaBlocked([w(undefined, 40, 5), w(undefined, 99.4, 168)]), [false, false]);
  assert.deepEqual(quotaBlocked([w(undefined, 99.6, 5), w(undefined, 100, 168)]), [false, false]);
});
