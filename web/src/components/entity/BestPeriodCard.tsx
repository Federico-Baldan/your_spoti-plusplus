import { useTranslation } from "react-i18next";
import type { BestPeriod } from "@/api/types";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { buildFromDateId } from "@/lib/stats";
import { Section } from "../Section";

/** The two months with the most plays, with their share of all plays of the entity. */
export function BestPeriodCard({ periods }: { periods: BestPeriod[] }) {
  const { t } = useTranslation("entity");
  const top = periods.slice(0, 2);
  return (
    <Section
      title={t("bestPeriod.title")}
      description={t("bestPeriod.description")}
    >
      {top.length === 0 ? (
        <p className="text-meta text-muted-foreground">{t("noData")}</p>
      ) : (
        <ol>
          {top.map((p) => {
            const share =
              p.total > 0 ? Math.floor((p.count / p.total) * 100) : 0;
            return (
              <li
                key={`${p._id.year}-${p._id.month ?? 0}`}
                className="text-ui flex min-h-11 flex-wrap items-center justify-between gap-x-4 border-t py-2"
              >
                <span className="font-semibold">
                  {DateFormatter.monthYear(buildFromDateId(p._id))}
                </span>
                <span className="tabular text-muted-foreground">
                  {t("bestPeriod.countShare", {
                    count: p.count,
                    n: formatNumber(p.count),
                    share,
                  })}
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </Section>
  );
}
