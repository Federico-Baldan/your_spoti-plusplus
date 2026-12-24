import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App";
import { ApiError } from "./api/client";
import { api } from "./api/endpoints";
import type { MeResponse } from "./api/types";

// A page whose chunk is gone after an upgrade.
vi.mock("@/pages/TopSongs", () => {
  throw new TypeError("Failed to fetch dynamically imported module");
});

const me = (guest: boolean): MeResponse => ({
  status: true,
  guest,
  user: {
    id: "u",
    username: "Ada",
    admin: false,
    settings: { darkMode: "light", language: "de", dateFormat: "default" },
    missingScopes: [],
  } as unknown as Extract<MeResponse, { status: true }>["user"],
});

const assign = vi.fn();

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
  vi.stubGlobal("location", { pathname: "/", search: "", assign });
  vi.stubGlobal(
    "fetch",
    vi.fn(() => Promise.resolve(new Response("null", { status: 200 }))),
  );
  localStorage.setItem("ys-remember-me", "true");
  vi.spyOn(api, "globalPreferences").mockResolvedValue({} as never);
  vi.spyOn(api, "accounts").mockResolvedValue([]);
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  localStorage.clear();
  assign.mockReset();
});

const open = (path: string) =>
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );

const settle = () => new Promise((r) => setTimeout(r, 300));

describe("when /api/me fails", () => {
  it.each(["/top/songs", "/login"])(
    "does not count as logged out (%s)",
    async (path) => {
      const call = vi
        .spyOn(api, "me")
        .mockRejectedValue(new ApiError(500, "BOOM", "boom"));
      open(path);
      const retry = await screen.findByRole("button", {
        name: "Erneut versuchen",
      });
      await settle();
      // "remember me" must not start a new round trip to Spotify
      expect(assign).not.toHaveBeenCalled();
      call.mockResolvedValue({ status: false });
      fireEvent.click(retry);
      await vi.waitFor(() => expect(assign).toHaveBeenCalledTimes(1));
    },
  );

  it("still sends a visitor without a session to the login", async () => {
    vi.spyOn(api, "me").mockResolvedValue({ status: false });
    open("/top/songs");
    await vi.waitFor(() => expect(assign).toHaveBeenCalledTimes(1));
  });
});

describe("a page that cannot be loaded", () => {
  it("says so and offers to reload", async () => {
    vi.spyOn(api, "me").mockResolvedValue(me(false));
    vi.spyOn(console, "error").mockImplementation(() => {});
    const reload = vi.fn();
    vi.stubGlobal("location", { pathname: "/", search: "", assign, reload });
    open("/top/songs");
    fireEvent.click(
      await screen.findByRole("button", { name: "Seite neu laden" }),
    );
    expect(reload).toHaveBeenCalled();
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });
});

describe("a guest on a shared Superlikes link", () => {
  it("is not asked for a login", async () => {
    vi.spyOn(api, "me").mockResolvedValue(me(true));
    const superlikes = vi.spyOn(api, "superlikes").mockResolvedValue([]);
    const contexts = vi.spyOn(api, "contexts").mockResolvedValue([]);
    // load the page chunk first, so that the wait below is about the route
    await import("./pages/Superlikes");
    await import("./pages/Home");
    open("/superlikes");
    await settle();
    expect(superlikes).not.toHaveBeenCalled();
    expect(contexts).not.toHaveBeenCalled();
  });
});

describe("the colour of the browser chrome", () => {
  it("follows the app's theme, not only the system's", async () => {
    const meta = document.createElement("meta");
    meta.name = "theme-color";
    meta.content = "#031716";
    document.head.append(meta);
    vi.spyOn(api, "me").mockResolvedValue(me(true)); // settings: light
    await import("./pages/Home");
    open("/");
    await vi.waitFor(() => expect(meta.content).toBe("#eef3f2"));
    meta.remove();
  });
});
