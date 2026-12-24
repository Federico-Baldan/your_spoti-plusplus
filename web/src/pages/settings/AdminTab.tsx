import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Eye, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type { Account, GlobalPreferences } from "@/api/types";
import { Section } from "@/components/Section";
import { LoadingRows, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { currentLanguage } from "@/i18n";
import { useApp, useUser } from "@/context/app-context";
import { DateFormatter } from "@/lib/date";
import { ConfirmDialog, SettingRow, SettingsColumns } from "./parts";

export default function AdminTab() {
  return (
    <SettingsColumns>
      <Accounts />
      <ServerPreferences />
    </SettingsColumns>
  );
}

function Accounts() {
  const { t } = useTranslation("settings");
  const me = useUser();
  const { accounts, startViewAs } = useApp();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<string | null>(null);
  const [toDelete, setToDelete] = useState<Account | null>(null);
  const isMe = (id: string) => id === me.id || id === me._id;
  const sorted = [...accounts].sort((a, b) =>
    a.username.localeCompare(b.username, currentLanguage()),
  );

  const setAdmin = async (a: Account, status: boolean) => {
    setPending(a.id);
    try {
      await api.setAdmin(a.id, status);
      toast.success(
        status
          ? t("adminTab.accounts.nowAdmin", { name: a.username })
          : t("adminTab.accounts.noLongerAdmin", { name: a.username }),
      );
    } catch (err) {
      if (err instanceof ApiError && err.code === "CANNOT_HAVE_ZERO_ADMIN")
        toast.error(t("adminTab.accounts.zeroAdmins"));
      else
        toast.error(
          t("adminTab.accounts.changeFailed", { error: errorText(err) }),
        );
    } finally {
      setPending(null);
      void queryClient.invalidateQueries({ queryKey: ["accounts"] });
      if (isMe(a.id)) void queryClient.invalidateQueries({ queryKey: ["me"] });
    }
  };

  return (
    <Section
      title={t("adminTab.accounts.title")}
      description={t("adminTab.accounts.description")}
    >
      {accounts.length === 0 && <LoadingRows rows={3} />}
      <ul>
        {sorted.map((a) => {
          const self = isMe(a.id);
          return (
            <li
              key={a.id}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3"
            >
              <div className="min-w-0 flex-1 basis-40">
                <p className="text-ui truncate font-semibold">
                  {a.username}
                  {self && (
                    <span className="text-muted-foreground font-normal">
                      {" "}
                      {t("adminTab.accounts.you")}
                    </span>
                  )}
                </p>
                <p className="text-meta text-muted-foreground">
                  {a.firstListenedAt
                    ? t("adminTab.accounts.firstSong", {
                        date: DateFormatter.dayMonthYear(
                          new Date(a.firstListenedAt),
                        ),
                      })
                    : t("adminTab.accounts.noSongs")}
                </p>
              </div>
              <label className="text-ui flex min-h-11 items-center gap-2">
                <Switch
                  checked={a.admin}
                  disabled={pending === a.id}
                  onCheckedChange={(v) => void setAdmin(a, v)}
                  aria-label={t("adminTab.accounts.adminLabel", {
                    name: a.username,
                  })}
                />
                {t("adminTab.accounts.admin")}
              </label>
              {!self && (
                <Button
                  variant="outline"
                  aria-label={t("adminTab.accounts.viewLabel", {
                    name: a.username,
                  })}
                  onClick={() => startViewAs(a.id)}
                >
                  <Eye className="size-4" aria-hidden />
                  {t("adminTab.accounts.view")}
                </Button>
              )}
              <Button
                variant="destructive"
                size="icon"
                aria-label={t("adminTab.accounts.deleteLabel", {
                  name: a.username,
                })}
                onClick={() => setToDelete(a)}
              >
                <Trash2 className="size-4" />
              </Button>
            </li>
          );
        })}
      </ul>

      <ConfirmDialog
        open={toDelete !== null}
        title={t("adminTab.accounts.confirmDeleteTitle", {
          name: toDelete?.username ?? "",
        })}
        description={t("adminTab.accounts.confirmDeleteDescription")}
        confirmLabel={t("adminTab.accounts.confirmDeleteButton")}
        destructive
        requireText={toDelete?.username}
        onClose={() => setToDelete(null)}
        onConfirm={async () => {
          if (!toDelete) return;
          try {
            await api.deleteUser(toDelete.id);
            toast.success(
              t("adminTab.accounts.deleted", { name: toDelete.username }),
            );
            if (isMe(toDelete.id)) {
              window.location.assign("/login");
              return;
            }
            void queryClient.invalidateQueries({ queryKey: ["accounts"] });
          } catch (err) {
            if (
              err instanceof ApiError &&
              err.code === "CANNOT_HAVE_ZERO_ADMIN"
            )
              toast.error(t("adminTab.accounts.zeroAdmins"));
            else
              toast.error(
                t("adminTab.accounts.deleteFailed", { error: errorText(err) }),
              );
          }
        }}
      >
        {toDelete !== null && isMe(toDelete.id) && (
          <p className="text-ui border-bad text-bad rounded-md border px-3 py-2">
            {t("adminTab.accounts.ownAccount")}
          </p>
        )}
      </ConfirmDialog>
    </Section>
  );
}

function ServerPreferences() {
  const { t } = useTranslation("settings");
  const { prefs } = useApp();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState<keyof GlobalPreferences | null>(null);

  const update = async (
    key: keyof GlobalPreferences,
    value: boolean,
    success: string,
  ) => {
    setBusy(key);
    try {
      await api.setGlobalPreferences({ [key]: value });
      toast.success(success);
    } catch (err) {
      toast.error(t("adminTab.server.saveFailed", { error: errorText(err) }));
    } finally {
      setBusy(null);
      void queryClient.invalidateQueries({ queryKey: ["global-preferences"] });
    }
  };

  return (
    <Section title={t("adminTab.server.title")}>
      {!prefs && <LoadingRows rows={2} />}
      {prefs && (
        <>
          <SettingRow
            label={t("adminTab.server.registrations")}
            htmlFor="pref-registrations"
            description={t("adminTab.server.registrationsDescription")}
          >
            <Switch
              id="pref-registrations"
              checked={prefs.allowRegistrations}
              disabled={busy !== null}
              onCheckedChange={(v) =>
                void update(
                  "allowRegistrations",
                  v,
                  v
                    ? t("adminTab.server.registrationsOn")
                    : t("adminTab.server.registrationsOff"),
                )
              }
            />
          </SettingRow>
          <SettingRow
            label={t("adminTab.server.affinity")}
            htmlFor="pref-affinity"
            description={t("adminTab.server.affinityDescription")}
          >
            <Switch
              id="pref-affinity"
              checked={prefs.allowAffinity}
              disabled={busy !== null}
              onCheckedChange={(v) =>
                void update(
                  "allowAffinity",
                  v,
                  v
                    ? t("adminTab.server.affinityOn")
                    : t("adminTab.server.affinityOff"),
                )
              }
            />
          </SettingRow>
        </>
      )}
    </Section>
  );
}
