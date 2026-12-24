import type { SlideId, StoryData, StoryPeriod } from "@/lib/story";
import type { Tone } from "./Stage";

export interface SlideProps {
  data: StoryData;
  period: StoryPeriod;
  /** "2026", "December 2026" or a date range. */
  periodName: string;
  /** First day the copy speaks of ("YYYY-MM-DD"). */
  from: string;
  /** Figures follow listening time instead of plays. */
  byTime: boolean;
}

export type Ground =
  "night" | "deep" | "ocean" | "dusty" | "slate" | "sand" | "aqua" | "mist";

/** The pale grounds take dark ink (index.css, .story[data-ground]). */
const PALE: readonly Ground[] = ["sand", "aqua", "mist"];

interface Field {
  ground: Ground;
  tone: Tone;
  solid: string;
  field?: string;
}

export const flat = (ground: Ground): Field => ({
  ground,
  tone: PALE.includes(ground) ? "dark" : "light",
  solid: `var(--story-${ground})`,
});

const DEPTH =
  "linear-gradient(170deg, var(--story-night) 30%, var(--story-deep) 75%, var(--story-ocean))";

/**
 * The ground and ink of each slide; the same in both themes. Grounds up to
 * three slides apart differ, because slides without data are left out.
 */
export const FIELDS: Record<SlideId, Field> = {
  opening: { ...flat("night"), field: DEPTH },
  hours: flat("deep"),
  day: flat("sand"),
  streak: flat("dusty"),
  hour: flat("aqua"),
  artist: flat("night"),
  artists: flat("deep"),
  song: flat("mist"),
  songs: flat("slate"),
  album: flat("ocean"),
  session: flat("sand"),
  first: flat("aqua"),
  year: flat("dusty"),
  genres: flat("ocean"),
  podcasts: flat("mist"),
  summary: {
    ...flat("night"),
    field: "linear-gradient(170deg, var(--story-night) 40%, var(--story-deep))",
  },
};
