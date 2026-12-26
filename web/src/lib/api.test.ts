import { describe, expect, it } from "vitest";
import {
  nearestWindowUnderMax,
  sortStatusIntervals,
  sortStatusWindows,
  statusWindowMs,
  windowsForInterval,
} from "./api";

describe("statusWindowMs", () => {
  it("maps known windows and falls back for unknown", () => {
    expect(statusWindowMs("1h")).toBe(3600_000);
    expect(statusWindowMs("3h")).toBe(3 * 3600_000);
    expect(statusWindowMs("7d")).toBe(7 * 24 * 3600_000);
    expect(statusWindowMs("nope")).toBe(24 * 3600_000);
  });
});

describe("sort helpers", () => {
  it("orders intervals finest to coarsest", () => {
    expect(sortStatusIntervals(["1d", "realtime", "5m"])).toEqual(["realtime", "5m", "1d"]);
  });

  it("orders windows shortest to longest", () => {
    expect(sortStatusWindows(["7d", "1h", "24h"])).toEqual(["1h", "24h", "7d"]);
  });
});

describe("windowsForInterval", () => {
  it("keeps only windows that fit under the interval max span", () => {
    const allowed = ["1h", "6h", "24h", "7d", "30d", "90d"];
    expect(windowsForInterval(allowed, "realtime")).toEqual(["1h", "6h", "24h"]);
    expect(windowsForInterval(allowed, "1d")).toEqual(allowed);
  });
});

describe("nearestWindowUnderMax", () => {
  it("prefers an allowed preferred window when it fits", () => {
    expect(nearestWindowUnderMax(["1h", "6h", "24h"], 24 * 3600_000, "6h")).toBe("6h");
  });

  it("picks the closest fitting window when preferred is too large", () => {
    expect(nearestWindowUnderMax(["1h", "6h", "24h"], 6 * 3600_000, "24h")).toBe("6h");
  });
});
