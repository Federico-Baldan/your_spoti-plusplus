import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HourClock } from "./HourClock";

const data = Array.from({ length: 24 }, (_, hour) => ({
  hour,
  value: hour === 22 ? 40 : hour === 8 ? 10 : 0,
  count: 0,
}));

const show = () =>
  render(
    <HourClock
      data={data}
      label="Anteil nach Uhrzeit"
      centre="stärkste Stunde"
      hourLabel={(h) => `${h} Uhr`}
      shareLabel={(v) => `${v} %`}
      renderTooltip={(d) => <p>Tipp {d.hour}</p>}
    />,
  );

describe("HourClock", () => {
  it("names the busiest hour in the centre and puts the tab stop on it", () => {
    const { container } = show();
    expect(screen.getAllByRole("img", { name: /Uhr/ })).toHaveLength(24);
    expect(screen.getByRole("img", { name: "22 Uhr: 40 %" })).toHaveAttribute(
      "tabindex",
      "0",
    );
    expect(container).toHaveTextContent("stärkste Stunde");
    expect(container).toHaveTextContent("22 Uhr");
  });

  it("goes round the dial with the arrows", () => {
    show();
    const peak = screen.getByRole("img", { name: "22 Uhr: 40 %" });
    peak.focus();
    fireEvent.keyDown(peak, { key: "ArrowRight" });
    const next = screen.getByRole("img", { name: "23 Uhr: 0 %" });
    expect(next).toHaveFocus();
    fireEvent.keyDown(next, { key: "ArrowRight" });
    expect(screen.getByRole("img", { name: "0 Uhr: 0 %" })).toHaveFocus();
  });

  it("shows the tooltip of the hour under the pointer", () => {
    show();
    fireEvent.pointerEnter(screen.getByRole("img", { name: "8 Uhr: 10 %" }));
    expect(screen.getByRole("tooltip")).toHaveTextContent("Tipp 8");
  });
});
