import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { storyPeriod, type StoryData } from "@/lib/story";
import { Slide } from "./Slide";

vi.mock("@/context/app-context", () => ({ useApp: () => ({ guest: false }) }));

function slide(id: "hours" | "summary", data: Partial<StoryData>) {
  return render(
    <MemoryRouter>
      <Slide
        id={id}
        data={data as StoryData}
        period={storyPeriod(new Date(2026, 0, 1), new Date(2026, 11, 31))}
        periodName="2026"
        from="2026-01-01"
        byTime={false}
        slides={[]}
        onStart={() => {}}
        onAgain={() => {}}
        allStats={() => {}}
      />
    </MemoryRouter>,
  );
}

const month = { _id: { year: 2026, month: 3 }, count: 3_600_000 * 5 };

describe("the hours while the period before is not there", () => {
  it.each([undefined, null])("show without a comparison (%s)", (previous) => {
    slide("hours", {
      time: [month],
      counts: [{ ...month, count: 7 }] as never,
      previous,
    });
    expect(screen.getByText("Stunden Musik")).toBeInTheDocument();
    expect(screen.queryByText(/im gleich langen Zeitraum/)).toBeNull();
  });
});

describe("the summary", () => {
  it("leaves out what could not be loaded, not 0", () => {
    slide("summary", { songs: null, time: null });
    expect(screen.queryByText("Hörzeit")).toBeNull();
    expect(screen.queryByText("Wiedergaben")).toBeNull();
  });
});
