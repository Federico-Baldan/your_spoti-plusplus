import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate } from "react-router";
import {
  ArrowUpCircle,
  DoorOpen,
  LogOut,
  ScrollText,
  Share2,
  UserRound,
} from "lucide-react";
import { toast } from "sonner";
import { getPublicToken } from "@/api/client";
import { api } from "@/api/endpoints";
import { ReleaseNotesDialog } from "@/components/ReleaseNotesDialog";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Segmented } from "@/components/ui/segmented";
import type { DarkMode } from "@/api/types";
import { useApp } from "@/context/app-context";
import { currentLanguage, setLanguage, type Language } from "@/i18n";
import { formatVersion } from "@/lib/format";
import { buildShareLink } from "@/lib/share";

const item =
  "text-ui flex min-h-11 w-full cursor-pointer items-center gap-3 rounded-md px-2 text-left hover:bg-accent -outline-offset-2";

/** Share, color scheme, language, release notes and leaving. */
export function AccountMenu() {
  const { t } = useTranslation("layout");
  const location = useLocation();
  const navigate = useNavigate();
  const {
    user,
    guest,
    viewedBy,
    intervalDetail,
    darkMode,
    setDarkMode,
    leaveGuestView,
  } = useApp();
  const version = useQuery({
    queryKey: ["version"],
    queryFn: api.version,
    staleTime: Infinity,
  });
  const [open, setOpen] = useState(false);
  const [notesOpen, setNotesOpen] = useState(false);
  const update = version.data?.update;

  const share = async () => {
    setOpen(false);
    const token = guest ? getPublicToken() : user?.publicToken;
    if (!token) {
      toast.error(t("sidebar.share.noLink"), {
        description: t("sidebar.share.noLinkHint"),
        action: {
          label: t("sidebar.share.open"),
          onClick: () => navigate("/settings/account"),
        },
      });
      return;
    }
    const link = buildShareLink(location, intervalDetail, token);
    try {
      await navigator.clipboard.writeText(link);
      toast.success(t("sidebar.share.copied"), {
        description: t("sidebar.share.copiedHint"),
      });
    } catch {
      toast.info(t("sidebar.share.link"), {
        description: link,
        duration: 15000,
      });
    }
  };

  const changeLanguage = (lang: Language) => {
    void setLanguage(lang);
    // The server writes notifications in the account's language.
    if (!guest) void api.setSetting("language", lang).catch(() => {});
  };

  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger
          aria-label={t("account.open")}
          className="border-input hover:bg-accent relative inline-flex size-11 cursor-pointer items-center justify-center rounded-md border"
        >
          <UserRound className="size-5" aria-hidden />
          {update && (
            <span className="bg-ring absolute -top-1 -right-1 size-2.5 rounded-[2px]">
              <span className="sr-only">{t("sidebar.updateAvailable")}</span>
            </span>
          )}
        </PopoverTrigger>
        <PopoverContent
          align="end"
          className="max-h-(--radix-popover-content-available-height) w-80 max-w-[calc(100vw-1rem)] overflow-y-auto p-3"
        >
          {user && (
            <p className="text-ui mb-2 px-2 font-semibold break-words">
              {viewedBy
                ? t("sidebar.viewing", { name: user.username })
                : guest
                  ? t("sidebar.guestAt", { name: user.username })
                  : user.username}
            </p>
          )}
          {!viewedBy && (
            <button type="button" onClick={() => void share()} className={item}>
              <Share2 className="size-4.5" aria-hidden />
              {t("sidebar.share.button")}
            </button>
          )}
          <div className="my-2 grid gap-1.5 border-t px-2 pt-2">
            <p className="text-meta text-muted-foreground">
              {t("account.theme")}
            </p>
            <Segmented<DarkMode>
              label={t("account.theme")}
              value={darkMode}
              onChange={setDarkMode}
              options={[
                { value: "follow", label: t("account.themeFollow") },
                { value: "light", label: t("account.themeLight") },
                { value: "dark", label: t("account.themeDark") },
              ]}
            />
            <p className="text-meta text-muted-foreground mt-1">
              {t("account.language")}
            </p>
            <Segmented<Language>
              label={t("account.language")}
              value={currentLanguage()}
              onChange={changeLanguage}
              options={(["de", "en", "it"] as const).map((l) => ({
                value: l,
                label: t(`common:language.${l}`, { lng: l }),
              }))}
            />
          </div>
          <div className="border-t pt-2">
            {version.data && (
              <button
                type="button"
                aria-haspopup="dialog"
                onClick={() => {
                  setOpen(false);
                  setNotesOpen(true);
                }}
                className={item}
              >
                <ScrollText className="size-4.5" aria-hidden />
                <span className="min-w-0 flex-1">{t("releaseNotes.open")}</span>
                <span className="text-meta text-muted-foreground tabular flex items-center gap-1">
                  {formatVersion(version.data.version)}
                  {update && (
                    <ArrowUpCircle
                      className="text-ring size-4"
                      aria-label={t("sidebar.updateAvailable")}
                    />
                  )}
                </span>
              </button>
            )}
            {guest ? (
              <button type="button" onClick={leaveGuestView} className={item}>
                <DoorOpen className="size-4.5" aria-hidden />
                {viewedBy ? t("guest.backToAccount") : t("guest.leave")}
              </button>
            ) : (
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  navigate("/logout");
                }}
                className={item}
              >
                <LogOut className="size-4.5" aria-hidden />
                {t("sidebar.logout")}
              </button>
            )}
          </div>
        </PopoverContent>
      </Popover>
      {version.data && (
        <ReleaseNotesDialog
          open={notesOpen}
          onOpenChange={setNotesOpen}
          version={version.data.version}
        />
      )}
    </>
  );
}
