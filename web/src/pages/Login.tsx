import { ErrorState } from "@/components/States";
import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useLocation, useSearchParams } from "react-router";
import { AlertCircle } from "lucide-react";
import { Attribution } from "@/components/Attribution";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { Logo } from "@/components/layout/Logo";
import { useApp } from "@/context/app-context";
import i18n from "@/i18n";
import { spotifyLoginUrl } from "@/lib/auth";

const REMEMBER_KEY = "ys-remember-me";

/** Messages for ?error= of the OAuth callback. */
export function loginErrorMessage(code: string): string {
  switch (code) {
    case "spotify_access_denied":
      return i18n.t("layout:login.errors.accessDenied");
    case "state_missing":
    case "state_mismatch":
      return i18n.t("layout:login.errors.state");
    case "me":
      return i18n.t("layout:login.errors.me");
    default:
      return i18n.t("layout:login.errors.failed", { code });
  }
}

// Decorative 24-hour listening profile: one bar per hour.
const PROFILE = [
  6, 3, 2, 1, 1, 2, 5, 14, 22, 18, 15, 17, 24, 20, 16, 19, 26, 34, 41, 47, 44,
  36, 24, 12,
];

export default function Login() {
  const { t } = useTranslation("layout");
  const { loaded, user, loadError, retryLoad } = useApp();
  const [params] = useSearchParams();
  const location = useLocation();
  const error = params.get("error");
  const from = (location.state as { from?: string } | null)?.from ?? "/";
  const [remember, setRemember] = useState(
    () => localStorage.getItem(REMEMBER_KEY) === "true",
  );
  const checkboxId = useId();

  useEffect(() => {
    document.title = t("login.documentTitle");
  }, [t]);

  // "Angemeldet bleiben": go straight to Spotify (not after an error, that would loop).
  useEffect(() => {
    if (
      loaded &&
      !user &&
      !loadError &&
      !error &&
      localStorage.getItem(REMEMBER_KEY) === "true"
    ) {
      window.location.assign(spotifyLoginUrl(from));
    }
  }, [loaded, user, loadError, error, from]);

  if (loaded && user) return <Navigate to={from} replace />;

  const max = Math.max(...PROFILE);

  return (
    <main className="page-frame grid min-h-dvh grid-cols-[minmax(0,1fr)] grid-rows-[auto_auto_1fr_auto] gap-x-12 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] lg:grid-rows-[auto_1fr_auto]">
      <section className="py-6 lg:col-span-2 lg:py-8">
        <Logo />
      </section>
      <section className="flex flex-col justify-center py-6 lg:py-10">
        <div className="max-w-xl">
          <h1 className="headline text-display">{t("login.title")}</h1>
          <p className="text-muted-foreground mt-4 max-w-[48ch]">
            {t("login.intro")}
          </p>

          {error && (
            <div
              role="alert"
              className="border-bad text-bad text-ui mt-6 flex items-start gap-2 rounded-md border px-3 py-2.5"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" aria-hidden />
              <span>{loginErrorMessage(error)}</span>
            </div>
          )}

          {loadError != null && (
            <ErrorState error={loadError} retry={retryLoad} className="mt-6" />
          )}

          <div className="mt-8 flex flex-col items-start gap-2">
            <Button
              size="lg"
              onClick={() => window.location.assign(spotifyLoginUrl(from))}
            >
              {t("login.signIn")}
            </Button>
            <div className="flex min-h-11 items-center gap-3">
              <Checkbox
                id={checkboxId}
                checked={remember}
                onCheckedChange={(v) => {
                  const on = v === true;
                  setRemember(on);
                  if (on) localStorage.setItem(REMEMBER_KEY, "true");
                  else localStorage.removeItem(REMEMBER_KEY);
                }}
              />
              <Label
                htmlFor={checkboxId}
                className="flex min-h-11 items-center font-normal"
              >
                {t("login.remember")}
              </Label>
            </div>
          </div>
          <p className="text-meta text-muted-foreground mt-4">
            {t("login.selfHosted")}
          </p>
        </div>
      </section>

      {/* Decoration: a day of listening, coloured by height. */}
      <section
        aria-hidden
        className="flex min-w-0 flex-col justify-end pb-6 lg:justify-center lg:py-10"
      >
        <div className="border-rule flex h-40 items-end gap-[2px] border-b-2 sm:gap-1 lg:h-[56vh]">
          {PROFILE.map((v, h) => (
            <div
              key={h}
              className="flex-1 rounded-t-[4px]"
              // One scale for the drawing, not one per column.
              style={{
                height: `${(v / max) * 100}%`,
                background: `linear-gradient(0deg, var(--bar-lo), var(--bar-hi)) bottom / 100% ${(max / v) * 100}% no-repeat`,
              }}
            />
          ))}
        </div>
        <div className="text-meta text-muted-foreground tabular mt-2 flex justify-between">
          <span>{t("login.hour", { hour: 0 })}</span>
          <span>{t("login.hour", { hour: 6 })}</span>
          <span>{t("login.hour", { hour: 12 })}</span>
          <span>{t("login.hour", { hour: 18 })}</span>
          <span>{t("login.hour", { hour: 23 })}</span>
        </div>
      </section>

      <Attribution className="mb-4 lg:col-span-2" />
    </main>
  );
}
