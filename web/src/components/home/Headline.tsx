import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import { Delta } from "@/components/Kpi";
import { ErrorState } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useApp } from "@/context/app-context";
import type { usePeriodTotals } from "@/hooks/use-period-totals";
import { intervalToDisplay } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { detailFromName } from "@/lib/intervals";
import { getPercentMore } from "@/lib/stats";

type Totals = ReturnType<typeof usePeriodTotals>;

const HOUR = 3_600_000;

/** The period in one sentence: the h1 of the home page. */
export function Headline({ totals }: { totals: Totals }) {
  const { t } = useTranslation("home");
  const { intervalDetail, setIntervalDetail, guest } = useApp();
  const period =
    intervalDetail.type === "preset"
      ? intervalDetail.name
      : intervalDetail.type === "userbased"
        ? "all"
        : "custom";
  const empty = !totals.loading && !totals.error && totals.plays === 0;

  // Nothing in this period: was anything ever recorded?
  const any = useQuery({
    queryKey: ["history", "any"],
    queryFn: () => api.history(undefined, undefined, 1, 0),
    enabled: empty,
  });
  const nothingEver = empty && any.data?.length === 0;

  const count = (
    key: "hours" | "minutes" | "plays" | "songs" | "artists",
    n: number,
  ) => t(`headline.${key}`, { count: n, n: formatNumber(n) });

  if (totals.error)
    return (
      <>
        <h1 className="headline text-title mb-4">{t("page.title")}</h1>
        <ErrorState error={totals.error} retry={totals.retry} />
      </>
    );
  if (totals.loading || (empty && any.isLoading))
    return (
      <>
        <h1 className="sr-only">{t("page.title")}</h1>
        <div aria-hidden className="grid gap-3">
          <Skeleton className="h-10 w-full max-w-3xl md:h-14" />
          <Skeleton className="h-10 w-2/3 max-w-xl md:h-14" />
        </div>
      </>
    );

  if (nothingEver)
    return (
      <>
        <h1 className="headline text-display max-w-[21em]">
          {t("accountEmpty.title")}
        </h1>
        <p className="text-muted-foreground mt-3 max-w-[55ch]">
          {t("accountEmpty.text")}
        </p>
        {!guest && (
          <Button asChild className="mt-4">
            <Link to="/settings/account">{t("accountEmpty.import")}</Link>
          </Button>
        )}
      </>
    );

  if (empty) {
    const wider = period === "today" ? "week" : period === "all" ? null : "all";
    return (
      <>
        <h1 className="headline text-display max-w-[21em]">
          {period === "today"
            ? t("empty.today")
            : t("empty.period", { period: t(`headline.period.${period}`) })}
        </h1>
        <p className="text-muted-foreground mt-3 max-w-[55ch]">
          {t("empty.text")}
        </p>
        {wider && (
          <Button
            variant="outline"
            className="mt-4"
            onClick={() => setIntervalDetail(detailFromName(wider))}
          >
            {wider === "week" ? t("empty.showWeek") : t("empty.showAll")}
          </Button>
        )}
      </>
    );
  }

  return (
    <>
      <h1
        className={
          totals.stale
            ? "headline text-display max-w-[21em] opacity-60"
            : "headline text-display max-w-[21em]"
        }
      >
        {t("headline.sentence", {
          time:
            totals.ms >= HOUR
              ? count("hours", Math.floor(totals.ms / HOUR))
              : count("minutes", Math.floor(totals.ms / 60_000)),
          period: t(`headline.period.${period}`),
          plays: count("plays", totals.plays),
          songs: count("songs", totals.songs),
          artists: count("artists", totals.artists),
        })}
      </h1>
      {period !== "all" && totals.msBefore > 0 && (
        <Delta
          className="mt-2 text-base"
          value={getPercentMore(totals.msBefore, totals.ms)}
          hint={t("headline.previous", {
            range: intervalToDisplay(
              totals.previous.start,
              totals.previous.end,
            ),
          })}
        />
      )}
    </>
  );
}
