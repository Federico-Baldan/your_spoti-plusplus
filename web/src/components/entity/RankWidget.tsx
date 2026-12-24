import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type { RankResponse } from "@/api/types";
import { formatNumber } from "@/lib/format";
import { positionOf } from "@/lib/rank";
import { cn } from "@/lib/utils";
import { Section } from "../Section";
import { ErrorState, LoadingRows } from "../States";

interface Props {
  /** Id of the entity this page shows (highlighted row). */
  currentId: string;
  rank: RankResponse | undefined;
  loading: boolean;
  error: unknown;
  retry: () => void;
  /** Name and link target of a neighbour id; undefined while it loads. */
  resolve: (
    id: string,
  ) => { name: string; href: string; cover?: ReactNode } | undefined;
  /** e.g. "Rang unter deinen Artists" */
  description: string;
}

/** Position in the all-time ranking with the direct neighbours. */
export function RankWidget({
  currentId,
  rank,
  loading,
  error,
  retry,
  resolve,
  description,
}: Props) {
  const { t } = useTranslation("entity");
  return (
    <Section title={t("rank.title")} description={description}>
      {loading ? (
        <LoadingRows rows={3} />
      ) : error ? (
        <ErrorState error={error} retry={retry} />
      ) : !rank || rank.results.length === 0 ? (
        <p className="text-meta text-muted-foreground">{t("rank.none")}</p>
      ) : (
        <ol>
          {rank.results.map((r, k) => {
            const info = resolve(r.id);
            const current = r.id === currentId;
            return (
              <li
                key={r.id}
                aria-current={current ? "true" : undefined}
                className={cn(
                  "flex min-h-14 items-center gap-3 border-t px-2 py-2",
                  current &&
                    "bg-signal-soft shadow-[inset_3px_0_0_var(--signal)]",
                )}
              >
                <span
                  className={cn(
                    "figure text-figure w-14 shrink-0",
                    current ? "text-signal" : "text-muted-foreground",
                  )}
                >
                  #{formatNumber(positionOf(rank, k))}
                </span>
                {info?.cover}
                <span className="text-ui min-w-0 flex-1 truncate">
                  {info ? (
                    current ? (
                      <span className="font-semibold">{info.name}</span>
                    ) : (
                      <Link to={info.href} className="hover:underline">
                        {info.name}
                      </Link>
                    )
                  ) : (
                    <span
                      className="bg-accent inline-block h-3 w-28 animate-pulse rounded-md"
                      aria-label={t("rank.loading")}
                    />
                  )}
                </span>
                <span className="tabular text-meta text-muted-foreground shrink-0">
                  {t("times", { count: r.count, n: formatNumber(r.count) })}
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </Section>
  );
}
