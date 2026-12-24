// The listening story: full screen, one slide at a time. The period comes
// from the link (the same parameters as a shared view), else this year.
import { useEffect, useMemo, useState } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { FIELDS, type SlideProps } from "@/components/story/context";
import { Layout } from "@/components/story/parts";
import { Slide } from "@/components/story/Slide";
import { Stage } from "@/components/story/Stage";
import { useStoryData } from "@/components/story/use-story-data";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useApp, useUser } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { useDocumentTitle } from "@/hooks/use-document-title";
import {
  queryToDetail,
  resolveInterval,
  type IntervalDetail,
} from "@/lib/intervals";
import { GLOBAL_PREFIX } from "@/lib/share";
import {
  dailyPlays,
  MIN_PLAYS,
  periodName,
  resolveSlide,
  slideIndex,
  storyPeriod,
  storySlides,
  type Slide as SlideInfo,
  type SlideId,
} from "@/lib/story";

const THIS_YEAR: IntervalDetail = { type: "preset", name: "year" };

export default function Story() {
  const { t } = useTranslation("story");
  const [params] = useSearchParams();
  const get = (k: string) => params.get(`${GLOBAL_PREFIX}${k}`);
  // A new period is a new story.
  const key = [get("name"), get("type"), get("start"), get("end")].join("|");
  useDocumentTitle(t("name"));
  return <Period key={key} />;
}

function Period() {
  const { t } = useTranslation("story");
  const { guest, setIntervalDetail } = useApp();
  const user = useUser();
  const navigate = useNavigate();
  const location = useLocation();
  const [params] = useSearchParams();
  const { openPlaylist, open: playlistOpen } = usePlaylist();

  // Fixed for the visit, so the query keys hold still.
  const [{ detail, interval }] = useState(() => {
    const detail = queryToDetail(params, GLOBAL_PREFIX) ?? THIS_YEAR;
    return {
      detail,
      interval: resolveInterval(detail, user.firstListenedAt),
    };
  });
  const period = useMemo(
    () => storyPeriod(interval.start, interval.end),
    [interval],
  );
  const { data, plays, failed, retry } = useStoryData(interval, period);
  const name = periodName(detail, interval);

  const origin = (location.state as { from?: string } | null)?.from ?? "/";
  const close = () => void navigate(origin);

  const [wanted] = useState(() =>
    Math.max(1, Number(params.get("slide")) || 1),
  );
  const [picked, setPicked] = useState<SlideId | null>(null);

  const tooLittle = plays !== null && plays < MIN_PLAYS;
  const slides: SlideInfo[] = useMemo(
    () =>
      plays === null || tooLittle
        ? [{ id: "opening", ready: false }]
        : storySlides(data, period),
    [data, period, plays, tooLittle],
  );
  const resolved =
    picked ?? (plays === null ? null : resolveSlide(slides, wanted));
  // Waiting for ?slide=n: show the first slide up to it that is not decided.
  const index = resolved
    ? slideIndex(slides, resolved)
    : Math.max(
        0,
        slides.slice(0, wanted).findIndex((s) => !s.ready),
      );
  const current = slides[index]!;
  if (resolved && resolved !== picked && !tooLittle) setPicked(resolved);

  const number = resolved && !tooLittle ? index + 1 : null;
  useEffect(() => {
    if (number === null) return;
    const next = new URLSearchParams(location.search);
    if (next.get("slide") === String(number)) return;
    next.set("slide", String(number));
    void navigate(
      { search: `?${next}` },
      { replace: true, state: location.state },
    );
  }, [number, location.search, location.state, navigate]);

  const frame = {
    name: t("name"),
    period: name,
    onClose: close,
    blocked: playlistOpen,
  };

  if (failed || tooLittle) {
    const showAll = () => {
      const next = new URLSearchParams({ [`${GLOBAL_PREFIX}name`]: "All" });
      void navigate(
        { search: `?${next}` },
        { replace: true, state: location.state },
      );
    };
    return (
      <Stage
        {...frame}
        slides={[{ id: "state", ready: true }]}
        index={0}
        onIndex={() => {}}
        tone="light"
        ground="night"
        field="var(--story-night)"
      >
        <Layout
          title={t(failed ? "error.title" : "empty.title")}
          actions={
            <>
              {failed ? (
                <Button className="story-primary" onClick={retry}>
                  {t("error.retry")}
                </Button>
              ) : (
                detail.type !== "userbased" && (
                  <Button className="story-primary" onClick={showAll}>
                    {t("empty.all")}
                  </Button>
                )
              )}
              <Button variant="outline" onClick={close}>
                {t("empty.close")}
              </Button>
            </>
          }
        >
          {t(failed ? "error.text" : "empty.text")}
        </Layout>
      </Stage>
    );
  }

  const field = FIELDS[current.id];
  // All time starts a day before the first play: say the first day with music.
  const firstPlayed =
    detail.type === "userbased" && data.songs
      ? [...dailyPlays(data.songs).keys()].sort()[0]
      : undefined;
  const props: SlideProps = {
    data,
    period,
    periodName: name,
    from: firstPlayed ?? period.first,
    byTime: user.settings.metricUsed === "duration",
  };
  return (
    <Stage
      {...frame}
      slides={slides}
      index={index}
      onIndex={(i) => setPicked(slides[i]!.id)}
      tone={field.tone}
      ground={field.ground}
      field={field.field ?? field.solid}
      solid={field.solid}
    >
      {current.ready ? (
        <Slide
          {...props}
          id={current.id}
          slides={slides}
          onStart={() => setPicked(slides[1]?.id ?? current.id)}
          onAgain={() => setPicked("opening")}
          allStats={() => setIntervalDetail(detail)}
          onCreatePlaylist={
            guest
              ? undefined
              : (songIds, suggestedName) =>
                  openPlaylist({ type: "specific", songIds }, { suggestedName })
          }
        />
      ) : (
        <Layout
          title={t("loading")}
          visual={<Skeleton className="story-skeleton" />}
        />
      )}
    </Stage>
  );
}
