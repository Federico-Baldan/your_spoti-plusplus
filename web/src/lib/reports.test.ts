import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { setDateLocale } from "./date";
import {
  REPORT_SANDBOX,
  formatBytes,
  formatReportPeriod,
  parseDay,
  reportSandbox,
} from "./reports";

describe("parseDay", () => {
  it("reads YYYY-MM-DD as local date", () => {
    const d = parseDay("2026-12-04");
    expect(d?.getFullYear()).toBe(2026);
    expect(d?.getMonth()).toBe(11);
    expect(d?.getDate()).toBe(4);
  });
  it("rejects other formats", () => {
    expect(parseDay("04.12.2026")).toBeNull();
  });
});

describe("formatReportPeriod", () => {
  beforeEach(() => setDateLocale("de-DE"));
  afterEach(() => setDateLocale("default"));
  it("formats both, one or no side", () => {
    expect(formatReportPeriod("2026-01-01", "2026-12-04")).toBe(
      "01.01.2026 – 04.12.2026",
    );
    expect(formatReportPeriod("2026-01-01", null)).toBe("ab 01.01.2026");
    expect(formatReportPeriod(null, "2026-12-04")).toBe("bis 04.12.2026");
    expect(formatReportPeriod(null, null)).toBe("");
  });
});

describe("formatBytes", () => {
  it("uses B, KB and MB", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1536)).toBe("2 KB");
    expect(formatBytes(1.25 * 1024 * 1024)).toBe("1,3 MB");
  });
});

describe("reportSandbox", () => {
  const app = "https://music.example";
  it("keeps the opaque origin on the app origin", () => {
    expect(reportSandbox("/report-view/t/index.html", app)).toBe(
      REPORT_SANDBOX,
    );
    expect(
      reportSandbox("https://music.example/report-view/t/index.html", app),
    ).toBe(REPORT_SANDBOX);
  });
  it("allows the own origin on a separate reports host", () => {
    expect(
      reportSandbox(
        "https://music-reports.example/report-view/t/index.html",
        app,
      ),
    ).toBe(`${REPORT_SANDBOX} allow-same-origin`);
  });
});
