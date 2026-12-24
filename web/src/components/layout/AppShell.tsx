import { useEffect, useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Navigate, useLocation, useNavigate } from "react-router";
import { Eye, PlugZap } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { spotifyLoginUrl } from "@/lib/auth";
import { ErrorState, PageLoading } from "../States";
import { SearchDialog, type SearchPick } from "../SearchDialog";
import { SpotifyExpiryBanner } from "@/components/SpotifyExpiryBanner";
import { SpotifyPauseBanner } from "../SpotifyPauseBanner";
import { Attribution } from "@/components/Attribution";
import { Banner } from "@/components/Banner";
import { BottomBar } from "./BottomBar";
import { Header } from "./Header";

/** Layout of all logged-in pages: header, banners, content, attribution. */
export function AppShell({ children }: { children: ReactNode }) {
  const { t } = useTranslation("layout");
  const [searchOpen, setSearchOpen] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();
  const { user } = useApp();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setSearchOpen(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // Scroll to top on page change.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

  const onPick = (pick: SearchPick) => {
    if (pick.kind === "track") navigate(`/song/${pick.item.id}`);
    else if (pick.kind === "artist") navigate(`/artist/${pick.item.id}`);
    else navigate(`/album/${pick.item.id}`);
  };

  return (
    <div className="flex min-h-dvh flex-col">
      <a
        href="#main"
        className="bg-primary text-primary-foreground text-ui sr-only z-50 rounded-md px-3 py-2 font-semibold focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        {t("appShell.skipToContent")}
      </a>
      <GuestBanner />
      <Header onOpenSearch={() => setSearchOpen(true)} />
      <ReconnectBanner />
      <SpotifyExpiryBanner expiresAt={user?.spotifyLoginExpiresAt} />
      <SpotifyPauseBanner until={user?.spotifyBlockedUntil} />
      <main id="main" className="page-frame flex-1 pt-6 pb-12 lg:pt-8">
        {children}
      </main>
      <div className="page-frame pb-[calc(5rem+env(safe-area-inset-bottom))] lg:pb-6">
        <Attribution />
      </div>
      <BottomBar />

      <SearchDialog
        open={searchOpen}
        onOpenChange={setSearchOpen}
        onPick={onPick}
      />
    </div>
  );
}

/** Renders children only for a logged-in user or guest; otherwise → /login. */
export function RequireUser({ children }: { children: ReactNode }) {
  const { t } = useTranslation("layout");
  const { loaded, user, loadError, retryLoad } = useApp();
  const location = useLocation();
  if (!loaded) {
    return (
      <div className="page-frame pt-8">
        <PageLoading label={t("appShell.loading")} />
      </div>
    );
  }
  if (loadError)
    return (
      <div className="page-frame pt-8">
        <ErrorState error={loadError} retry={retryLoad} />
      </div>
    );
  if (!user)
    return (
      <Navigate
        to="/login"
        replace
        state={{ from: location.pathname + location.search }}
      />
    );
  return <>{children}</>;
}

/** Pages that guests must not see (settings, affinity). */
export function RequireOwner({ children }: { children: ReactNode }) {
  const { guest } = useApp();
  if (guest) return <Navigate to="/" replace />;
  return <>{children}</>;
}

function GuestBanner() {
  const { t } = useTranslation("layout");
  const { guest, user, viewedBy, leaveGuestView } = useApp();
  if (!guest || !user) return null;
  return (
    <div className="bg-secondary border-b">
      <div className="page-frame text-ui flex flex-wrap items-center gap-x-4 gap-y-2 py-2">
        <Eye className="text-ring size-5 shrink-0" aria-hidden />
        <p className="min-w-0 flex-1 basis-60">
          <Trans
            t={t}
            i18nKey={viewedBy ? "guest.adminBanner" : "guest.guestBanner"}
            values={{ name: user.username }}
            components={{ strong: <strong /> }}
          />
        </p>
        <Button size="sm" variant="outline" onClick={leaveGuestView}>
          {viewedBy ? t("guest.backToAccount") : t("guest.leave")}
        </Button>
      </div>
    </div>
  );
}

const DISMISS_KEY = "ys-reconnect-dismissed";

function ReconnectBanner() {
  const { t } = useTranslation("layout");
  const { guest, user } = useApp();
  const missing = user?.missingScopes ?? [];
  const noToken = user?.hasSpotifyToken === false;
  const signature = noToken ? "no-token" : [...missing].sort().join(" ");
  const [dismissed, setDismissed] = useState(() => {
    try {
      return localStorage.getItem(DISMISS_KEY);
    } catch {
      return null;
    }
  });

  if (
    guest ||
    !user ||
    (!noToken && missing.length === 0) ||
    dismissed === signature
  )
    return null;

  const dismiss = () => {
    try {
      localStorage.setItem(DISMISS_KEY, signature);
    } catch {
      // ignore
    }
    setDismissed(signature);
  };

  return (
    <Banner
      role="region"
      label={t("reconnectBanner.title")}
      icon={PlugZap}
      title={t("reconnectBanner.title")}
      onDismiss={dismiss}
      dismissLabel={t("reconnectBanner.dismiss")}
      action={
        <Button
          size="sm"
          onClick={() => window.location.assign(spotifyLoginUrl())}
        >
          {t("reconnectBanner.title")}
        </Button>
      }
    >
      <p>
        {noToken
          ? t("reconnectBanner.noToken")
          : t("reconnectBanner.missingScopes")}
      </p>
    </Banner>
  );
}
