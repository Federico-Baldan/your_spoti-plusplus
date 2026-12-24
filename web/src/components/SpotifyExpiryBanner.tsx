import { useState } from "react";
import { CalendarClock } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Banner } from "@/components/Banner";
import { Button } from "@/components/ui/button";
import { spotifyLoginUrl } from "@/lib/auth";
import { DateFormatter } from "@/lib/date";

const WARN_MS = 30 * 24 * 60 * 60 * 1000;

/**
 * Spotify ends a login 180 days after it, and tracking stops with it. Shown in
 * the last 30 days; not dismissible, logging in again removes it.
 */
export function SpotifyExpiryBanner({
  expiresAt,
}: {
  expiresAt?: number | null;
}) {
  const { t } = useTranslation("layout");
  const [now] = useState(() => Date.now());
  if (!expiresAt || expiresAt - now > WARN_MS) return null;
  return (
    <Banner
      role="region"
      label={t("spotifyExpiry.title")}
      icon={CalendarClock}
      title={t("spotifyExpiry.title")}
      action={
        <Button
          size="sm"
          onClick={() => window.location.assign(spotifyLoginUrl())}
        >
          {t("spotifyExpiry.button")}
        </Button>
      }
    >
      <p>
        {t("spotifyExpiry.text", {
          date: DateFormatter.dayMonthYear(new Date(expiresAt)),
        })}
      </p>
    </Banner>
  );
}
