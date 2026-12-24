import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { StoryButton } from "./StoryButton";

vi.mock("@/context/app-context", () => ({
  useApp: () => ({ intervalDetail: { type: "preset", name: "month" } }),
}));

function Landed() {
  const { search, state } = useLocation();
  return (
    <p>
      {decodeURIComponent(search)} {(state as { from: string }).from}
    </p>
  );
}

describe("StoryButton", () => {
  it("takes the period along and remembers where to come back to", () => {
    render(
      <MemoryRouter initialEntries={["/top/songs?x=1"]}>
        <Routes>
          <Route path="/top/songs" element={<StoryButton />} />
          <Route path="/story" element={<Landed />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(
      screen.getByRole("link", { name: "Hörgeschichte abspielen" }),
    );
    expect(screen.getByText("?gname=This+month /top/songs?x=1")).toBeVisible();
  });
});
