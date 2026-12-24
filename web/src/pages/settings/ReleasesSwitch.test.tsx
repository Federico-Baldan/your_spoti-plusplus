import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import { ReleasesSwitch } from "./ReleasesSwitch";

let settings: { releasesTracking?: boolean } = {};
vi.mock("@/context/app-context", () => ({
  useUser: () => ({ settings }),
  useApp: () => ({ refreshUser: vi.fn() }),
}));

describe("ReleasesSwitch", () => {
  afterEach(() => vi.restoreAllMocks());

  it("is on by default and switches the lookup off", async () => {
    settings = {};
    const save = vi.spyOn(api, "setSetting").mockResolvedValue(undefined);
    render(<ReleasesSwitch />);
    const box = screen.getByRole("switch", {
      name: "Nach Neuerscheinungen suchen",
    });
    expect(box).toBeChecked();
    fireEvent.click(box);
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith("releasesTracking", false),
    );
  });

  it("shows that it is off", () => {
    settings = { releasesTracking: false };
    render(<ReleasesSwitch />);
    expect(screen.getByRole("switch")).not.toBeChecked();
  });
});
