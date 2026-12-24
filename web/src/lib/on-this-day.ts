// Days of the "On this day" page, as "MM-DD".

/** A leap year, so that stepping through the days includes 29 February. */
const LEAP = 2024;

export function shiftDay(date: string, by: number): string {
  const [m, d] = date.split("-").map(Number);
  const t = new Date(Date.UTC(LEAP, (m ?? 1) - 1, (d ?? 1) + by));
  return t.toISOString().slice(5, 10);
}

/** A day that some year has: "04-31" is none. */
export const isDay = (v: string | null): v is string =>
  v !== null && /^\d{2}-\d{2}$/.test(v) && shiftDay(v, 0) === v;
