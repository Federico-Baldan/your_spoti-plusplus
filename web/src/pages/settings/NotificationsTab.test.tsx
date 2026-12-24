import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "@/api/endpoints";
import type { NotificationSettings } from "@/api/types";
import i18n, { LANGUAGES } from "@/i18n";
import { NOTIFICATION_EVENTS } from "@/lib/notifications";
import NotificationsTab from "./NotificationsTab";

const personal: NotificationSettings = {
  configured: true,
  events: { weekly: false, new_releases: true },
};
const admin: NotificationSettings = {
  ...personal,
  instance: {
    mode: "key",
    events: { reconnect: true, app_updated: false },
    tags: { problems: "ops" },
    quietStart: "",
    quietEnd: "",
    digestTime: "09:00",
    maxPerDay: 20,
    lastError: null,
  },
};

const show = (data: NotificationSettings) => {
  vi.spyOn(api, "notifications").mockResolvedValue(data);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NotificationsTab />
    </QueryClientProvider>,
  );
};

describe("NotificationsTab", () => {
  afterEach(() => vi.restoreAllMocks());

  it("has a label for every event in every language", () => {
    for (const lng of LANGUAGES)
      for (const key of Object.values(NOTIFICATION_EVENTS).flat())
        expect(
          i18n.exists(`notifications:events.${key}`, { lng }),
          `${lng} ${key}`,
        ).toBe(true);
  });

  it("shows an account only its own switches and saves one", async () => {
    const save = vi
      .spyOn(api, "saveNotificationEvents")
      .mockResolvedValue(undefined);
    show(personal);
    const weekly = await screen.findByRole("switch", {
      name: "Wochenrückblick",
    });
    expect(weekly).not.toBeChecked();
    expect(
      screen.getByRole("switch", { name: "Neue Veröffentlichungen" }),
    ).toBeChecked();
    expect(screen.queryByRole("button", { name: "Testen" })).toBeNull();
    expect(screen.getByText(/kann sie dort lesen/)).toBeInTheDocument();
    fireEvent.click(weekly);
    await waitFor(() => expect(save).toHaveBeenCalledWith({ weekly: true }));
    await waitFor(() => expect(weekly).toBeChecked());
  });

  it("lets an admin save the delivery options and test them", async () => {
    const save = vi
      .spyOn(api, "saveNotificationInstance")
      .mockResolvedValue(undefined);
    const test = vi
      .spyOn(api, "testNotification")
      .mockResolvedValue({ sent: false, code: "partial" });
    show(admin);
    fireEvent.change(
      await screen.findByLabelText("Höchstens Nachrichten pro Tag"),
      { target: { value: "5" } },
    );
    expect(screen.getByLabelText("Tag für Probleme")).toHaveValue("ops");
    fireEvent.click(screen.getByRole("button", { name: "Speichern" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        expect.objectContaining({ maxPerDay: 5, digestTime: "09:00" }),
      ),
    );
    expect(
      screen.getByRole("switch", { name: "Spotify-Verbindung verloren" }),
    ).toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: "Testen" }));
    expect(
      await screen.findByText(/kein Dienst den Tag hat/),
    ).toBeInTheDocument();
    expect(test).toHaveBeenCalledWith("");
  });

  it("says how to set up Apprise when it is not", async () => {
    show({ ...admin, configured: false });
    expect(await screen.findByText(/APPRISE_API_URL/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Testen" })).toBeDisabled();
  });

  it("shows why the last delivery failed", async () => {
    show({
      ...admin,
      instance: {
        ...admin.instance!,
        lastError: { code: "unreachable", at: "2027-03-10T12:00:00Z" },
      },
    });
    expect(await screen.findByText(/nicht erreichbar/)).toBeInTheDocument();
  });
});
