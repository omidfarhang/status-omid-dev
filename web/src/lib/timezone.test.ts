import { describe, expect, it } from "vitest";
import {
  formatWallClock,
  isValidTimeZone,
  maintenanceTouchesLocalDay,
  occurrenceOnLocalDay,
  wallClockToIso,
} from "./timezone";

describe("timezone helpers", () => {
  it("uses the profile calendar on a 23-hour day", () => {
    const window = {
      starts_at: "2026-03-09T04:15:00Z", ends_at: "2026-03-09T04:45:00Z",
      timezone: "UTC", recurrence: "",
    };
    expect(maintenanceTouchesLocalDay(window, new Date(2026, 2, 8), "America/New_York")).toBe(false);
    expect(maintenanceTouchesLocalDay(window, new Date(2026, 2, 9), "America/New_York")).toBe(true);
  });
  it("validates IANA zones", () => {
    expect(isValidTimeZone("UTC")).toBe(true);
    expect(isValidTimeZone("America/New_York")).toBe(true);
    expect(isValidTimeZone("Not/AZone")).toBe(false);
    expect(isValidTimeZone("")).toBe(false);
  });

  it("round-trips wall clock in a fixed offset zone", () => {
    const iso = wallClockToIso("2024-06-15T14:30", "UTC");
    expect(iso).toBe("2024-06-15T14:30:00.000Z");
    expect(formatWallClock(iso, "UTC")).toBe("2024-06-15T14:30");
  });

  it("interprets wall clock in America/New_York (EDT)", () => {
    // 2024-06-15 14:30 EDT = 18:30 UTC
    const iso = wallClockToIso("2024-06-15T14:30", "America/New_York");
    expect(iso).toBe("2024-06-15T18:30:00.000Z");
    expect(formatWallClock(iso, "America/New_York")).toBe("2024-06-15T14:30");
  });

  it("marks one-shot overlap on local day", () => {
    const w = {
      starts_at: "2024-06-15T10:00:00.000Z",
      ends_at: "2024-06-15T12:00:00.000Z",
      timezone: "UTC",
      recurrence: "",
    };
    // Local day construction — use UTC noon components via Date ctor in local TZ;
    // assert using the same Date the calendar builds.
    const day = new Date(2024, 5, 15);
    expect(maintenanceTouchesLocalDay(w, day)).toBe(true);
    expect(maintenanceTouchesLocalDay(w, new Date(2024, 5, 16))).toBe(false);
  });

  it("marks weekly recurrence only on matching weekday with clock duration", () => {
    // Weekly from Sat 2024-06-15 18:00–20:00 UTC
    const w = {
      starts_at: "2024-06-15T18:00:00.000Z",
      ends_at: "2024-06-15T20:00:00.000Z",
      timezone: "UTC",
      recurrence: "weekly",
    };
    const sat = new Date(2024, 5, 22); // next Saturday
    const sun = new Date(2024, 5, 23);
    expect(maintenanceTouchesLocalDay(w, sat)).toBe(true);
    expect(maintenanceTouchesLocalDay(w, sun)).toBe(false);
    const occ = occurrenceOnLocalDay(w, sat);
    expect(occ).not.toBeNull();
    expect(occ!.start.toISOString()).toBe("2024-06-22T18:00:00.000Z");
    expect(occ!.end.toISOString()).toBe("2024-06-22T20:00:00.000Z");
  });

  it("does not mark every day for a short daily window outside the clock", () => {
    const w = {
      starts_at: "2024-06-15T18:00:00.000Z",
      ends_at: "2024-06-15T19:00:00.000Z",
      timezone: "UTC",
      recurrence: "daily",
    };
    // Day still touches because occurrence runs that calendar day in local time.
    // Using UTC zone + local Date: if local is UTC-ish this holds; for extreme offsets
    // the helper still keys off occurrence overlap with local midnight range.
    expect(maintenanceTouchesLocalDay(w, new Date(2024, 5, 16))).toBe(true);
    expect(maintenanceTouchesLocalDay(w, new Date(2024, 5, 14))).toBe(false);
  });
});
