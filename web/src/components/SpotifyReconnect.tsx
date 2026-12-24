import { PlugZap } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router";
import { ApiError } from "@/api/client";
import { Button } from "@/components/ui/button";
import { spotifyLoginUrl } from "@/lib/auth";
import { cn } from "@/lib/utils";

/**
 * Call to action "Spotify neu verbinden" for SPOTIFY_RELOGIN / MISSING_SCOPES
 * (same look as the reconnect banner in AppShell). Returns to the current page.
 */
export function SpotifyReconnect({
  error,
  missingScopes,
  text,
  className,
}: {
  error?: unknown;
  missingScopes?: string[];
  text?: string;
  className?: string;
}) {
  const { t } = useTranslation("components");
  const location = useLocation();
  const code = error instanceof ApiError ? error.code : "";
  const scopes =
    missingScopes && missingScopes.length > 0 ? missingScopes : null;
  const detail =
    text ??
    (code === "SPOTIFY_RELOGIN"
      ? t("spotifyReconnect.detailRelogin")
      : t("spotifyReconnect.detailMissingScopes"));
  const scopeText =
    scopes?.join(", ") ??
    (code === "MISSING_SCOPES" && error instanceof ApiError
      ? error.message
      : "");

  // Inside a page it sits where the section would be, ruled like one.
  return (
    <div
      role="alert"
      className={cn(
        "border-rule flex items-start gap-3 border-t-2 pt-4",
        className,
      )}
    >
      <PlugZap className="text-ring mt-0.5 size-5 shrink-0" aria-hidden />
      <div className="text-ui min-w-0 flex-1">
        <p className="font-semibold">{t("spotifyReconnect.title")}</p>
        <p className="text-muted-foreground mt-1 max-w-[65ch]">
          {t("spotifyReconnect.returnHint", { detail })}
        </p>
        {scopeText && (
          <p className="text-meta text-muted-foreground mt-1 break-words">
            {t("spotifyReconnect.missingScopes", { scopes: scopeText })}
          </p>
        )}
        <Button
          className="mt-3"
          onClick={() =>
            window.location.assign(
              spotifyLoginUrl(location.pathname + location.search),
            )
          }
        >
          {t("spotifyReconnect.title")}
        </Button>
      </div>
    </div>
  );
}
