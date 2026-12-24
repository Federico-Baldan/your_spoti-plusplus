import { describe, expect, it } from "vitest";
import { cn } from "./utils";

describe("cn", () => {
  it("keeps a type size next to a text color", () => {
    expect(cn("text-meta text-muted-foreground")).toBe(
      "text-meta text-muted-foreground",
    );
    expect(cn("text-figure", "text-bad")).toBe("text-figure text-bad");
  });

  it("lets a later type size, radius or shadow win", () => {
    expect(cn("text-ui", "text-title")).toBe("text-title");
    expect(cn("rounded-art", "rounded-art-lg")).toBe("rounded-art-lg");
    expect(cn("shadow-lg", "shadow-overlay")).toBe("shadow-overlay");
  });
});
