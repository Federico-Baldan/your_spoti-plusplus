import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { toast } from "sonner";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import Backups from "./Backups";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));
vi.mock("@/components/PageHeader", () => ({
  PageHeader: ({ actions }: { actions: React.ReactNode }) => <>{actions}</>,
}));

const overview = {
  running: false,
  failed: false,
  limited: false,
  lastRunAt: "2026-06-01T00:00:00Z",
  nextRunAt: null,
  missingScopes: [],
  playlists: [],
};

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

async function backUp(failed: boolean, limited = false) {
  vi.spyOn(api, "backups")
    .mockResolvedValueOnce(overview)
    .mockResolvedValueOnce({ ...overview, running: true })
    .mockResolvedValue({ ...overview, failed, limited });
  vi.spyOn(api, "runBackup").mockResolvedValue({} as never);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <Backups />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Jetzt sichern" }));
}

describe("Back up now", () => {
  it("reports a failed run as failed", async () => {
    await backUp(true);
    await vi.waitFor(() => expect(toast.error).toHaveBeenCalled(), {
      timeout: 4000,
    });
    expect(toast.success).not.toHaveBeenCalledWith("Sicherung abgeschlossen");
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("says that the request limit stopped a run, not that it failed", async () => {
    await backUp(false, true);
    await vi.waitFor(() => expect(toast.info).toHaveBeenCalled(), {
      timeout: 4000,
    });
    expect(toast.error).not.toHaveBeenCalled();
    expect(toast.success).not.toHaveBeenCalledWith("Sicherung abgeschlossen");
    expect(screen.getByText(/Anfragelimit/)).toBeInTheDocument();
  });

  it("reports a good run as finished", async () => {
    await backUp(false);
    await vi.waitFor(
      () =>
        expect(toast.success).toHaveBeenCalledWith("Sicherung abgeschlossen"),
      { timeout: 4000 },
    );
    expect(toast.error).not.toHaveBeenCalled();
  });
});
