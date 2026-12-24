import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { ChevronRight, Share2 } from "lucide-react";
import type { ReportEntry } from "@/api/types";
import { Badge } from "@/components/backups/Badge";
import { relativeTime } from "@/lib/date";
import { formatReportPeriod } from "@/lib/reports";

/** Row of the listening reports; the whole row opens the report. */
export function ReportRow({ entry }: { entry: ReportEntry }) {
  const { t } = useTranslation("reports");
  const period = formatReportPeriod(entry.periodFrom, entry.periodTo);
  const [failed, setFailed] = useState<string>();
  return (
    <Link
      to={`/reports/${encodeURIComponent(entry.id)}`}
      className="hover:bg-accent/60 group flex items-center gap-4 border-t py-4 -outline-offset-2"
    >
      {entry.coverUrl && entry.coverUrl !== failed && (
        <img
          src={entry.coverUrl}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          onError={() => setFailed(entry.coverUrl)}
          className="rounded-art bg-accent hidden h-16 w-28 shrink-0 object-contain sm:block"
        />
      )}
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <h2 className="text-figure section-title break-words">
            {entry.title}
          </h2>
          {entry.shared && (
            <Badge>
              <Share2 aria-hidden />
              {t("card.shared")}
            </Badge>
          )}
        </div>
        {period && (
          <p className="text-meta text-muted-foreground tabular">{period}</p>
        )}
        {entry.summary && (
          <p className="text-ui mt-1 line-clamp-2 max-w-[70ch]">
            {entry.summary}
          </p>
        )}
        <p className="text-meta text-muted-foreground mt-1">
          {[
            entry.createdBy ? t("byline.by", { name: entry.createdBy }) : null,
            t("byline.updated", {
              time: relativeTime(new Date(entry.updatedAt)),
            }),
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </div>
      <ChevronRight
        className="text-muted-foreground size-5 shrink-0"
        aria-hidden
      />
    </Link>
  );
}
