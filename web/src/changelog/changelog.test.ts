import { describe, expect, it } from "vitest";
import changelog from "./CHANGELOG.md?raw";

const files = import.meta.glob<string>("./CHANGELOG*.md", {
  eager: true,
  query: "?raw",
  import: "default",
});

/** "## v1.2.0 · …" headings, in file order. */
function versions(md: string): string[] {
  return [...md.matchAll(/^## (v\d+\.\d+\.\d+)\b/gm)].map((m) => m[1] ?? "");
}

describe("changelog", () => {
  it("is written in English only", () => {
    expect(Object.keys(files)).toEqual(["./CHANGELOG.md"]);
  });

  it("lists the versions newest first", () => {
    const found = versions(changelog);
    expect(found.length).toBeGreaterThan(0);
    const sorted = [...found].sort((a, b) =>
      b.localeCompare(a, undefined, { numeric: true }),
    );
    expect(found).toEqual(sorted);
  });
});
