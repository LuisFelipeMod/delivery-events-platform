import test from "node:test";
import assert from "node:assert/strict";
import { nextAction, timeline, probeStatus } from "../src/demo.ts";

test("actions require their predecessor and stop at delivery", () => {
  assert.equal(nextAction(), null);
  assert.equal(nextAction("received"), "dispatch");
  assert.equal(nextAction("out_for_delivery"), "deliver");
  assert.equal(nextAction("delivered"), null);
});

test("independent consumers never imply each other's completion", () => {
  const early = timeline("t0", undefined, {
    status: "received",
    history: [{ status: "received", occurredAt: "t1" }],
  });
  assert.deepEqual(
    early.map((x) => x.time),
    ["t0", undefined, "t1", undefined, undefined],
  );
  assert.deepEqual(
    timeline("t0", "t1").map((x) => x.time),
    ["t0", "t1", undefined, undefined, undefined],
  );
});

test("tracking uses the matching event timestamp, not chronological order", () => {
  const rows = timeline("t0", "t3", {
    status: "out_for_delivery",
    history: [
      { status: "received", occurredAt: "t2" },
      { status: "out_for_delivery", occurredAt: "t1" },
    ],
  });
  assert.deepEqual(
    rows.map((x) => x.time),
    ["t0", "t3", "t2", "t1", undefined],
  );
});

test("an unreachable probe does not report a database or broker failure", () => {
  assert.deepEqual([true, false, undefined].map(probeStatus), ["up", "down", "unknown"]);
});
