import { createCn } from "cn/config";

// The type, radius and shadow tokens of index.css must be known to the merger,
// else `text-meta text-muted-foreground` reads as two colors and loses the size.
export const cn = createCn({
  extend: {
    theme: {
      text: [
        "display",
        "title",
        "section",
        "figure-lg",
        "figure",
        "ui",
        "meta",
      ],
      radius: ["art", "art-lg"],
      shadow: ["overlay"],
    },
  },
});
