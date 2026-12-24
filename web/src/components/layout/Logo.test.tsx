import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Logo } from "./Logo";

describe("Logo", () => {
  it("shows the symbol beside the name, hidden from screen readers", () => {
    render(<Logo />);
    const name = screen.getByText("your_spoti++");
    const symbol = name.parentElement!.querySelector("img")!;
    expect(symbol.getAttribute("alt")).toBe("");
    expect(symbol.getAttribute("src")).toContain("svg");
  });
});
