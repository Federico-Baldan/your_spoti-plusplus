import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { ArtistLinks, TrackLink } from "@/components/Links";
import { RankRow } from "@/components/RankRow";
import { Section } from "@/components/Section";

/**
 * The latest earlier year of today. Hidden with less than a year of history
 * and when nothing was played on this day.
 */
export function OnThisDayCard() {
  const { t } = useTranslation("onThisDay");
  const q = useQuery({
    queryKey: ["on-this-day", ""],
    queryFn: () => api.onThisDay(),
    staleTime: 60 * 60 * 1000,
  });
  const year = q.data?.hasFullYear ? q.data.years[0] : undefined;
  if (!year) return null;
  return (
    <Section
      title={t("title")}
      description={t("yearsAgo", { count: year.yearsAgo })}
      actions={
        <Link
          to="/on-this-day"
          className="text-ui hit-44 font-semibold underline underline-offset-4"
        >
          {t("allYears")}
        </Link>
      }
    >
      <ul>
        {year.tracks.map((track) => (
          <RankRow
            key={track.id}
            cover={
              <SpotifyCover
                item="track"
                id={track.id}
                name={track.name}
                images={track.album.images}
                size={40}
              />
            }
            title={<TrackLink track={track} />}
            meta={<ArtistLinks artists={track.artists} />}
            actions={<PlayButton trackId={track.id} name={track.name} />}
          />
        ))}
      </ul>
    </Section>
  );
}
