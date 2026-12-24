import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it, vi } from "vitest";
import Affinity from "./Affinity";

const account = (id: string, username: string, affinity: boolean) => ({
  id,
  username,
  affinity,
  admin: false,
  firstListenedAt: null,
});
vi.mock("@/context/app-context", () => ({
  useApp: () => ({
    user: { _id: "me", id: "me", username: "Ada" },
    prefs: { allowAffinity: true },
    // what an admin gets: all accounts
    accounts: [
      account("me", "Ada", false),
      account("b", "Bob", true),
      account("c", "Cleo", false),
    ],
  }),
}));
vi.mock("@/components/IntervalSelector", () => ({
  IntervalSelector: () => null,
}));

// Radix checkboxes measure themselves; jsdom has no ResizeObserver.
vi.stubGlobal(
  "ResizeObserver",
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);

describe("Affinity", () => {
  it("offers only accounts that opted in", () => {
    render(
      <MemoryRouter>
        <Affinity />
      </MemoryRouter>,
    );
    expect(screen.getByRole("checkbox", { name: "Bob" })).toBeInTheDocument();
    expect(screen.queryByRole("checkbox", { name: "Cleo" })).toBeNull();
  });
});
