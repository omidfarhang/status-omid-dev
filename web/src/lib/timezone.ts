/** IANA timezone + wall-clock helpers for datetime-local fields. */

const pad = (n: number) => String(n).padStart(2, "0");

/** Common zones for combobox suggestions (plus UTC / browser zone at call sites). */
export const COMMON_TIMEZONES = [
  "UTC",
  "Africa/Cairo",
  "Africa/Johannesburg",
  "America/Chicago",
  "America/Denver",
  "America/Los_Angeles",
  "America/New_York",
  "America/Sao_Paulo",
  "America/Toronto",
  "Asia/Dubai",
  "Asia/Hong_Kong",
  "Asia/Kolkata",
  "Asia/Seoul",
  "Asia/Shanghai",
  "Asia/Singapore",
  "Asia/Tokyo",
  "Asia/Tehran",
  "Australia/Sydney",
  "Europe/Amsterdam",
  "Europe/Berlin",
  "Europe/Istanbul",
  "Europe/London",
  "Europe/Moscow",
  "Europe/Paris",
  "Pacific/Auckland",
] as const;

/** Deduped suggestion list with UTC and the browser zone first. */
export function timezoneSuggestions(browserTz?: string): string[] {
  const browser = (browserTz || "").trim();
  const out: string[] = [];
  const seen = new Set<string>();
  const push = (z: string) => {
    if (!z || seen.has(z)) return;
    seen.add(z);
    out.push(z);
  };
  push("UTC");
  if (browser && browser !== "UTC") push(browser);
  for (const z of COMMON_TIMEZONES) push(z);
  return out;
}

export type ZonedParts = {
  year: number;
  month: number;
  day: number;
  hour: number;
  minute: number;
  second: number;
  weekday: number; // 0=Sun .. 6=Sat
};

export function isValidTimeZone(tz: string): boolean {
  const trimmed = tz.trim();
  if (!trimmed) return false;
  try {
    Intl.DateTimeFormat(undefined, { timeZone: trimmed });
    return true;
  } catch {
    return false;
  }
}

export function resolveTimeZone(tz: string | null | undefined): string {
  const t = (tz ?? "").trim();
  if (t && isValidTimeZone(t)) return t;
  return "UTC";
}

function zonedPartsFormatter(timeZone: string): Intl.DateTimeFormat {
  return new Intl.DateTimeFormat("en-US", {
    timeZone,
    weekday: "short",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  });
}

const WEEKDAY_MAP: Record<string, number> = {
  Sun: 0,
  Mon: 1,
  Tue: 2,
  Wed: 3,
  Thu: 4,
  Fri: 5,
  Sat: 6,
};

export function getZonedParts(date: Date, timeZone: string): ZonedParts {
  const parts = zonedPartsFormatter(timeZone).formatToParts(date);
  const map: Record<string, string> = {};
  for (const p of parts) {
    if (p.type !== "literal") map[p.type] = p.value;
  }
  return {
    year: Number(map.year),
    month: Number(map.month),
    day: Number(map.day),
    hour: Number(map.hour),
    minute: Number(map.minute),
    second: Number(map.second),
    weekday: WEEKDAY_MAP[map.weekday] ?? 0,
  };
}

/** Format a UTC instant as `YYYY-MM-DDTHH:mm` wall clock in `timeZone`. */
export function formatWallClock(isoOrDate: string | Date, timeZone: string): string {
  const d = typeof isoOrDate === "string" ? new Date(isoOrDate) : isoOrDate;
  if (Number.isNaN(d.getTime())) return "";
  const tz = resolveTimeZone(timeZone);
  const p = getZonedParts(d, tz);
  return `${p.year}-${pad(p.month)}-${pad(p.day)}T${pad(p.hour)}:${pad(p.minute)}`;
}

/**
 * Parse `YYYY-MM-DDTHH:mm` (or with seconds) as wall clock in `timeZone`,
 * returning a UTC ISO string.
 */
export function wallClockToIso(local: string, timeZone: string): string {
  const m = local.trim().match(/^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/);
  if (!m) {
    const fallback = new Date(local);
    if (Number.isNaN(fallback.getTime())) throw new Error("invalid datetime");
    return fallback.toISOString();
  }
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const hour = Number(m[4]);
  const minute = Number(m[5]);
  const second = Number(m[6] ?? "0");
  const tz = resolveTimeZone(timeZone);
  return wallClockPartsToDate(year, month, day, hour, minute, second, tz).toISOString();
}

export function wallClockPartsToDate(
  year: number,
  month: number,
  day: number,
  hour: number,
  minute: number,
  second: number,
  timeZone: string,
): Date {
  const tz = resolveTimeZone(timeZone);
  // Treat wall clock as UTC, then correct by the zone offset at that instant.
  let utcGuess = Date.UTC(year, month - 1, day, hour, minute, second);
  for (let i = 0; i < 3; i++) {
    const p = getZonedParts(new Date(utcGuess), tz);
    const asUtc = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second);
    const diff = asUtc - utcGuess;
    const target = Date.UTC(year, month - 1, day, hour, minute, second);
    const next = target - diff;
    if (next === utcGuess) break;
    utcGuess = next;
  }
  return new Date(utcGuess);
}

function lastDayOfMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

function datesTouchingRange(rangeStart: Date, rangeEnd: Date, timeZone: string): ZonedParts[] {
  const out: ZonedParts[] = [];
  const seen = new Set<string>();
  // Sample every 12h plus endpoints so DST / long ranges still cover calendar dates.
  const step = 12 * 60 * 60 * 1000;
  for (let t = rangeStart.getTime(); t < rangeEnd.getTime() + step; t += step) {
    const p = getZonedParts(new Date(Math.min(t, rangeEnd.getTime() - 1)), timeZone);
    const key = `${p.year}-${p.month}-${p.day}`;
    if (!seen.has(key)) {
      seen.add(key);
      out.push(p);
    }
  }
  return out;
}

function recurrenceMatches(
  recurrence: string,
  candidateDay: number,
  candidateWeekday: number,
  startDay: number,
  startWeekday: number,
  year: number,
  month: number,
): boolean {
  if (recurrence === "daily") return true;
  if (recurrence === "weekly") return candidateWeekday === startWeekday;
  if (recurrence === "monthly") {
    if (candidateDay === startDay) return true;
    // Mirror backend clamp: Jan 31 → Feb 28/29.
    const last = lastDayOfMonth(year, month);
    return startDay > last && candidateDay === last;
  }
  return false;
}

/** Whether any occurrence of `w` overlaps the browser-local calendar day of `day`. */
export function maintenanceTouchesLocalDay(
  w: {
    starts_at: string;
    ends_at: string;
    timezone: string;
    recurrence: string;
    recurrence_until?: string | null;
  },
  day: Date,
): boolean {
  const dayStart = new Date(day.getFullYear(), day.getMonth(), day.getDate());
  const dayEnd = new Date(dayStart.getTime() + 24 * 60 * 60 * 1000);
  const starts = new Date(w.starts_at);
  const ends = new Date(w.ends_at);
  if (Number.isNaN(starts.getTime()) || Number.isNaN(ends.getTime())) return false;
  const durationMs = ends.getTime() - starts.getTime();
  if (durationMs <= 0) return false;

  if (!w.recurrence) {
    return starts < dayEnd && ends > dayStart;
  }

  if (dayEnd <= starts) return false;
  const until = w.recurrence_until ? new Date(w.recurrence_until) : null;
  if (until && !Number.isNaN(until.getTime()) && dayStart >= until) return false;

  const tz = resolveTimeZone(w.timezone);
  const startParts = getZonedParts(starts, tz);
  const probeFrom = new Date(Math.max(starts.getTime(), dayStart.getTime() - durationMs));
  const candidates = datesTouchingRange(probeFrom, dayEnd, tz);

  for (const c of candidates) {
    if (
      !recurrenceMatches(
        w.recurrence,
        c.day,
        c.weekday,
        startParts.day,
        startParts.weekday,
        c.year,
        c.month,
      )
    ) {
      continue;
    }
    const occStart = wallClockPartsToDate(
      c.year,
      c.month,
      c.day,
      startParts.hour,
      startParts.minute,
      startParts.second,
      tz,
    );
    if (occStart < starts) continue;
    if (until && occStart >= until) continue;
    const occEnd = new Date(occStart.getTime() + durationMs);
    if (occStart < dayEnd && occEnd > dayStart) return true;
  }
  return false;
}

/** Occurrence interval that overlaps the browser-local day, if any. */
export function occurrenceOnLocalDay(
  w: {
    starts_at: string;
    ends_at: string;
    timezone: string;
    recurrence: string;
    recurrence_until?: string | null;
  },
  day: Date,
): { start: Date; end: Date } | null {
  const dayStart = new Date(day.getFullYear(), day.getMonth(), day.getDate());
  const dayEnd = new Date(dayStart.getTime() + 24 * 60 * 60 * 1000);
  const starts = new Date(w.starts_at);
  const ends = new Date(w.ends_at);
  if (Number.isNaN(starts.getTime()) || Number.isNaN(ends.getTime())) return null;
  const durationMs = ends.getTime() - starts.getTime();
  if (durationMs <= 0) return null;

  if (!w.recurrence) {
    if (starts < dayEnd && ends > dayStart) return { start: starts, end: ends };
    return null;
  }

  if (dayEnd <= starts) return null;
  const until = w.recurrence_until ? new Date(w.recurrence_until) : null;
  if (until && !Number.isNaN(until.getTime()) && dayStart >= until) return null;

  const tz = resolveTimeZone(w.timezone);
  const startParts = getZonedParts(starts, tz);
  const probeFrom = new Date(Math.max(starts.getTime(), dayStart.getTime() - durationMs));
  const candidates = datesTouchingRange(probeFrom, dayEnd, tz);

  for (const c of candidates) {
    if (
      !recurrenceMatches(
        w.recurrence,
        c.day,
        c.weekday,
        startParts.day,
        startParts.weekday,
        c.year,
        c.month,
      )
    ) {
      continue;
    }
    const occStart = wallClockPartsToDate(
      c.year,
      c.month,
      c.day,
      startParts.hour,
      startParts.minute,
      startParts.second,
      tz,
    );
    if (occStart < starts) continue;
    if (until && occStart >= until) continue;
    const occEnd = new Date(occStart.getTime() + durationMs);
    if (occStart < dayEnd && occEnd > dayStart) return { start: occStart, end: occEnd };
  }
  return null;
}
