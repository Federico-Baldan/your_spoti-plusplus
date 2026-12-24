import { useQuery } from "@tanstack/react-query";
import { ExternalLink, Waypoints } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import { Cover } from "@/components/Cover";
import { Section } from "@/components/Section";
import { DateFormatter } from "@/lib/date";
import { formatNumber, imageFromUrl } from "@/lib/format";
import {
  historyLines,
  skipRateText,
  sourceDetailHref,
  sourceLink,
  sourceName,
  typeLabel,
} from "@/lib/sources";

/**
 * "Quellen" on the song page: where the song is played and where it is
 * skipped (per source), plus the data export split into chosen vs passive.
 * Parts without data are hidden; without any data the card is hidden.
 */
export function TrackSourcesCard({ trackId }: { trackId: string }) {
  const { t } = useTranslation("entity");
  const q = useQuery({
    queryKey: ["track-sources", trackId],
    queryFn: () => api.trackSources(trackId),
  });
  const data = q.data;
  if (!data) return null;

  const sources = data.sources.filter((s) => s.plays > 0 || s.events > 0);
  const lines = historyLines(data.history);
  if (sources.length === 0 && lines.length === 0) return null;

  return (
    <Section
      title={t("trackSources.title")}
      description={t("trackSources.description")}
    >
      <div className="grid grid-cols-1 gap-8 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        {sources.length > 0 && (
          <section
            aria-label={t("trackSources.title")}
            className="grid grid-cols-1 content-start gap-2"
          >
            <ul>
              {sources.map((s, i) => {
                const link = sourceLink(s);
                const name = sourceName(s);
                const skips = skipRateText(s.skips, s.events);
                return (
                  <li
                    key={`${s.uri}-${i}`}
                    className="flex min-h-14 flex-wrap items-center gap-x-3 border-t py-2 sm:flex-nowrap"
                  >
                    {s.type === "none" || !s.image ? (
                      <span
                        className="bg-accent text-muted-foreground rounded-art flex size-10 shrink-0 items-center justify-center"
                        aria-hidden
                      >
                        <Waypoints className="size-4" />
                      </span>
                    ) : (
                      <Cover
                        images={imageFromUrl(s.image)}
                        size={40}
                        kind={s.type === "artist" ? "artist" : "album"}
                      />
                    )}
                    <div className="min-w-0 flex-1">
                      <span className="flex max-w-full items-center gap-1">
                        <Link
                          to={sourceDetailHref(s.uri)}
                          className="text-ui truncate font-semibold hover:underline"
                          title={t("trackSources.details", { name })}
                        >
                          {name}
                        </Link>
                        {link?.external && (
                          <a
                            href={link.href}
                            target="_blank"
                            rel="noreferrer"
                            className="text-muted-foreground hover:text-foreground hit-44 shrink-0"
                            title={t("trackSources.openInSpotify")}
                          >
                            <ExternalLink className="size-3.5" aria-hidden />
                            <span className="sr-only">
                              {t("trackSources.openNameInSpotify", { name })}
                            </span>
                          </a>
                        )}
                      </span>
                      <span className="text-meta text-muted-foreground block">
                        {name !== typeLabel(s.type) && (
                          <>{typeLabel(s.type)} · </>
                        )}
                        {t("trackSources.plays", {
                          count: s.plays,
                          n: formatNumber(s.plays),
                        })}
                        {s.events > 0 && (
                          <>
                            {" · "}
                            {t("trackSources.measured", {
                              count: s.events,
                              n: formatNumber(s.events),
                            })}
                          </>
                        )}
                      </span>
                    </div>
                    {skips && (
                      <span className="tabular text-meta text-muted-foreground w-full pl-13 sm:w-auto sm:shrink-0 sm:pl-0 sm:text-right">
                        {skips}
                      </span>
                    )}
                  </li>
                );
              })}
            </ul>
            {data.unknownPlays > 0 && (
              <p className="text-meta text-muted-foreground">
                {data.contextSince
                  ? t("trackSources.unknownPlaysSince", {
                      count: data.unknownPlays,
                      n: formatNumber(data.unknownPlays),
                      date: DateFormatter.dayMonthYear(
                        new Date(data.contextSince),
                      ),
                    })
                  : t("trackSources.unknownPlays", {
                      count: data.unknownPlays,
                      n: formatNumber(data.unknownPlays),
                    })}
              </p>
            )}
          </section>
        )}

        {lines.length > 0 && (
          <section
            aria-labelledby="track-history"
            className="grid grid-cols-1 content-start gap-2"
          >
            <h3 id="track-history" className="text-ui font-semibold">
              {t("trackSources.historyTitle")}
            </h3>
            <dl className="text-ui">
              {lines.map((l) => (
                <div
                  key={l.label}
                  className="flex flex-wrap items-baseline justify-between gap-x-3 border-t py-2"
                >
                  <dt className="text-muted-foreground">{l.label}</dt>
                  <dd className="tabular font-medium">{l.value}</dd>
                </div>
              ))}
            </dl>
            <p className="text-meta text-muted-foreground">
              {t("trackSources.historyHint")}
            </p>
          </section>
        )}
      </div>
    </Section>
  );
}
