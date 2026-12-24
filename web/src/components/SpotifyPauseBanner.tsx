import { useEffect, useState } from "react";
import { Hourglass } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Banner } from "@/components/Banner";
import { DateFormatter } from "@/lib/date";

/** Notice while Spotify accepts no requests (quota or a long rate limit). */
export function SpotifyPauseBanner({ until }: { until?: number | null }) {
  const { t } = useTranslation("layout");
  // The server reports running pauses only, but the account data is not asked
  // again when the pause ends: the notice leaves by itself.
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!until || until <= now) return;
    // A timer cannot wait longer than 2^31 ms: then it is set again.
    const wait = Math.min(Math.max(until - Date.now(), 0), 2 ** 31 - 1);
    const timer = setTimeout(() => setNow(Date.now()), wait);
    return () => clearTimeout(timer);
  }, [until, now]);
  if (!until || until <= now) return null;
  return (
    <Banner role="status" icon={Hourglass}>
      <p>
        {t("spotifyPause.text", {
          time: DateFormatter.dateTime(new Date(until)),
        })}
      </p>
    </Banner>
  );
}
