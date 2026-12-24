import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { buildYearGrid } from "@/lib/calendar";
import { setDateLocale } from "@/lib/date";
import { MonthList } from "./MonthList";
import { MonthStrips } from "./MonthStrips";

const props = {
  months: buildYearGrid(2026, [
    { date: "2026-04-24", count: 73, durationMs: 312 * 60000 },
    { date: "2026-04-25", count: 2, durationMs: 60000 },
  ]),
  selected: null,
  today: "2026-12-24",
  streak: { start: "2026-04-24", end: "2026-04-25", days: 2 },
  topDay: "2026-04-24",
  streakFocus: false,
};

const day = (date: string) =>
  document.querySelector<HTMLButtonElement>(`[data-date="${date}"]`)!;

beforeAll(() => setDateLocale("de-DE"));

describe("MonthStrips", () => {
  it("names each day, its month and the longest streak", () => {
    render(<MonthStrips {...props} onSelect={() => {}} />);
    expect(day("2026-04-24")).toHaveAccessibleName(
      "Freitag, 24. April 2026: 73 Wiedergaben, 312 Min., Teil deiner längsten Serie",
    );
    expect(day("2026-04-26")).toHaveAccessibleName(
      "Sonntag, 26. April 2026: keine Wiedergaben",
    );
    const april = screen.getByRole("group", {
      name: "April, 75 Wiedergaben",
    });
    expect(within(april).getAllByRole("button")).toHaveLength(30);
    expect(april).toHaveTextContent("Stärkster Tag: 73");
  });

  it("disables future days", () => {
    render(<MonthStrips {...props} onSelect={() => {}} />);
    expect(day("2026-12-25")).toBeDisabled();
  });

  it("has one tab stop and moves by month with up and down", () => {
    const onSelect = vi.fn();
    render(<MonthStrips {...props} onSelect={onSelect} />);
    const all = document.querySelectorAll<HTMLButtonElement>("[data-date]");
    expect([...all].filter((b) => b.tabIndex === 0)).toEqual([
      day("2026-04-24"),
    ]);
    day("2026-04-24").focus();
    fireEvent.keyDown(day("2026-04-24"), { key: "ArrowDown" });
    expect(day("2026-05-24")).toHaveFocus();
    expect(day("2026-05-24").tabIndex).toBe(0);
    fireEvent.click(day("2026-05-24"));
    expect(onSelect).toHaveBeenCalledWith("2026-05-24");
  });

  it("shows a tooltip and closes it with Escape", () => {
    render(<MonthStrips {...props} onSelect={() => {}} />);
    fireEvent.focus(day("2026-04-24"));
    expect(screen.getByRole("tooltip")).toHaveTextContent("73");
    fireEvent.keyDown(day("2026-04-24"), { key: "Escape" });
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });
});

describe("MonthList", () => {
  it("opens on the month of the top day, one row per day", () => {
    render(<MonthList {...props} onSelect={() => {}} />);
    expect(
      screen.getByRole("button", { name: "April, 75 Wiedergaben" }),
    ).toHaveAttribute("aria-pressed", "true");
    expect(document.querySelectorAll("[data-date]")).toHaveLength(30);
    fireEvent.click(screen.getByRole("button", { name: "Nächster Monat" }));
    expect(
      screen.getByRole("button", { name: "Mai, 0 Wiedergaben" }),
    ).toHaveAttribute("aria-pressed", "true");
  });

  it("shows the current month only up to today and no later month", () => {
    render(<MonthList {...props} selected="2026-12-01" onSelect={() => {}} />);
    expect(document.querySelectorAll("[data-date]")).toHaveLength(24);
    expect(
      screen.getByRole("button", { name: "Nächster Monat" }),
    ).toBeDisabled();
  });
});
