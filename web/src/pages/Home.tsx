import { useTranslation } from "react-i18next";
import { History } from "@/components/History";
import { Headline } from "@/components/home/Headline";
import { LatestReport } from "@/components/home/LatestReport";
import { ListeningByHour } from "@/components/home/ListeningByHour";
import { OnThisDayCard } from "@/components/home/OnThisDayCard";
import { TimeAxis } from "@/components/home/TimeAxis";
import { TopArtistsColumn, TopSongsColumn } from "@/components/home/TopColumns";
import { IntervalSelector } from "@/components/IntervalSelector";
import { StoryButton } from "@/components/StoryButton";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { useApp } from "@/context/app-context";
import { usePeriodTotals } from "@/hooks/use-period-totals";

export default function Home() {
  const { t } = useTranslation("home");
  const { guest, intervalDetail, setIntervalDetail } = useApp();
  const totals = usePeriodTotals();
  useDocumentTitle(t("page.title"));
  const empty = !totals.loading && !totals.error && totals.plays === 0;
  return (
    <div className="grid gap-12">
      <div>
        <Headline totals={totals} />
        <div className="mt-6 mb-6 flex flex-wrap items-center justify-between gap-3">
          <IntervalSelector
            value={intervalDetail}
            onChange={setIntervalDetail}
          />
          {!empty && <StoryButton />}
        </div>
        {!empty && <TimeAxis />}
      </div>
      {!empty && (
        <div className="cols cols-3">
          <TopArtistsColumn />
          <TopSongsColumn />
          <ListeningByHour calendarLink />
        </div>
      )}
      <History />
      <OnThisDayCard />
      {!guest && <LatestReport />}
    </div>
  );
}
