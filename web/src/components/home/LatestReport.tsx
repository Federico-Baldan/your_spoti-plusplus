import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import { Section } from "@/components/Section";
import { Button } from "@/components/ui/button";
import { formatReportPeriod } from "@/lib/reports";

/** The newest listening report (nothing when there is none). */
export function LatestReport() {
  const { t } = useTranslation("home");
  const q = useQuery({ queryKey: ["reports"], queryFn: api.reportList });
  const w = q.data?.[0];
  if (!w) return null;
  const period = formatReportPeriod(w.periodFrom, w.periodTo);
  return (
    <Section title={t("latestReport.title")}>
      <div className="flex items-center gap-4 border-t pt-3">
        <div className="min-w-0 flex-1">
          <p className="text-ui truncate font-semibold">{w.title}</p>
          <p className="text-meta text-muted-foreground line-clamp-2">
            {w.summary || period || t("latestReport.fallback")}
          </p>
        </div>
        <Button asChild variant="outline">
          <Link
            to={`/reports/${encodeURIComponent(w.id)}`}
            aria-label={`${t("latestReport.open")}: ${w.title}`}
          >
            {t("latestReport.open")}
          </Link>
        </Button>
      </div>
    </Section>
  );
}
