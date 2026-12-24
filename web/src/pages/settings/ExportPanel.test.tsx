import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setDateZone } from "@/lib/date";
import ExportPanel from "./ExportPanel";

// jsdom has no layout; the select scrolls its highlighted option into view.
Element.prototype.scrollIntoView = () => {};

const link = () => screen.getByRole("link", { name: "ZIP herunterladen" });
const query = () =>
  new URL(link().getAttribute("href")!, "http://app.invalid").searchParams;

describe("ExportPanel", () => {
  afterEach(() => {
    vi.useRealTimers();
    setDateZone(undefined);
  });

  it("downloads every dataset as CSV without IP addresses by default", () => {
    render(<ExportPanel />);
    expect(link().getAttribute("href")).toMatch(/^\/api\/export\?/);
    expect(link()).toHaveAttribute("download");
    expect(query().get("format")).toBe("csv");
    expect(query().get("datasets")).toBe(
      "plays,streaming_history,playback_events,superlikes,song_contexts,spotify_top",
    );
    expect(query().has("ip")).toBe(false);
  });

  it("follows the choices", () => {
    render(<ExportPanel />);
    fireEvent.click(screen.getByRole("checkbox", { name: "Superlikes" }));
    fireEvent.click(screen.getByRole("radio", { name: "JSON" }));
    fireEvent.click(screen.getByRole("checkbox", { name: /IP-Adressen/ }));
    expect(query().get("format")).toBe("json");
    expect(query().get("datasets")).not.toContain("superlikes");
    expect(query().get("ip")).toBe("true");
  });

  it("offers no download without a dataset", () => {
    render(<ExportPanel />);
    for (const box of screen.getAllByRole("checkbox", { checked: true }))
      fireEvent.click(box);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "ZIP herunterladen" }),
    ).toBeDisabled();
  });

  // 10 June 2026 is a Wednesday; Rome is two hours ahead of UTC then.
  const choose = async (
    user: ReturnType<typeof userEvent.setup>,
    o: string,
  ) => {
    await user.click(screen.getByRole("combobox", { name: "Zeitraum" }));
    await user.click(await screen.findByRole("option", { name: o }));
  };
  const fixed = () => {
    vi.useFakeTimers({
      toFake: ["Date"],
      now: new Date("2026-06-10T12:00:00Z"),
    });
    setDateZone("Europe/Rome");
  };

  it("exports everything unless a range is chosen", () => {
    render(<ExportPanel />);
    expect(query().has("start")).toBe(false);
    expect(query().has("end")).toBe(false);
  });

  it("leaves a running period open at the end", async () => {
    fixed();
    const user = userEvent.setup();
    render(<ExportPanel />);
    await choose(user, "Diese Woche");
    expect(query().get("start")).toBe("2026-06-07T22:00:00.000Z");
    expect(query().has("end")).toBe(false);
    await choose(user, "Gesamt");
    expect(query().has("start")).toBe(false);
  });

  it("includes the whole last day of an own range", async () => {
    fixed();
    const user = userEvent.setup();
    render(<ExportPanel />);
    await choose(user, "Eigener Zeitraum");
    fireEvent.change(screen.getByLabelText("Von"), {
      target: { value: "2026-03-02" },
    });
    fireEvent.change(screen.getByLabelText("Bis (einschließlich)"), {
      target: { value: "2026-03-03" },
    });
    await user.click(
      screen.getByRole("button", { name: "Zeitraum übernehmen" }),
    );
    // the server's end is exclusive
    expect(query().get("start")).toBe("2026-03-01T23:00:00.000Z");
    expect(query().get("end")).toBe("2026-03-03T23:00:00.000Z");
  });
});
