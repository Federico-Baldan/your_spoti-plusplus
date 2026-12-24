import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import { AffinitySwitch } from "./AffinitySwitch";

let settings: { affinitySharing?: boolean } = {};
vi.mock("@/context/app-context", () => ({
  useUser: () => ({ settings }),
  useApp: () => ({ refreshUser: vi.fn() }),
}));

describe("AffinitySwitch", () => {
  afterEach(() => vi.restoreAllMocks());

  it("is off by default, says what others see and turns sharing on", async () => {
    settings = {};
    const save = vi.spyOn(api, "setSetting").mockResolvedValue(undefined);
    render(<AffinitySwitch />);
    const box = screen.getByRole("switch", {
      name: "Andere dürfen sich mit mir vergleichen",
    });
    expect(box).not.toBeChecked();
    expect(screen.getByText(/wie oft genau du/)).toBeInTheDocument();
    fireEvent.click(box);
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith("affinitySharing", true),
    );
  });

  it("shows that it is on", () => {
    settings = { affinitySharing: true };
    render(<AffinitySwitch />);
    expect(screen.getByRole("switch")).toBeChecked();
  });
});
