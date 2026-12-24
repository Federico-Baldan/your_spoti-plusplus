import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import { Section } from "@/components/Section";
import { errorText } from "@/components/States";
import { Switch } from "@/components/ui/switch";
import { useApp, useUser } from "@/context/app-context";
import { SettingRow } from "./parts";

/** Turns the lookup of new releases of followed artists on or off. */
export function ReleasesSwitch() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const { refreshUser } = useApp();
  const [busy, setBusy] = useState(false);
  const id = useId();
  const enabled = user.settings.releasesTracking !== false;

  const set = async (value: boolean) => {
    setBusy(true);
    try {
      await api.setSetting("releasesTracking", value);
      toast.success(
        value
          ? t("statisticsTab.releases.enabled")
          : t("statisticsTab.releases.disabled"),
      );
      await refreshUser();
    } catch (err) {
      toast.error(
        t("statisticsTab.releases.saveFailed", { error: errorText(err) }),
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <Section title={t("statisticsTab.releases.title")}>
      <SettingRow
        label={t("statisticsTab.releases.label")}
        description={t("statisticsTab.releases.description")}
        htmlFor={id}
      >
        <Switch
          id={id}
          checked={enabled}
          disabled={busy}
          onCheckedChange={(v) => void set(v)}
        />
      </SettingRow>
    </Section>
  );
}
