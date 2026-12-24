import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import { Section } from "@/components/Section";
import { errorText } from "@/components/States";
import { Switch } from "@/components/ui/switch";
import { useApp, useUser } from "@/context/app-context";
import { SettingRow } from "./parts";

/** Opts the account in to affinity: others may compare themselves with it. */
export function AffinitySwitch() {
  const { t } = useTranslation("settings");
  const user = useUser();
  const { refreshUser } = useApp();
  const [busy, setBusy] = useState(false);
  const id = useId();
  const enabled = user.settings.affinitySharing === true;

  const set = async (value: boolean) => {
    setBusy(true);
    try {
      await api.setSetting("affinitySharing", value);
      toast.success(
        value
          ? t("accountTab.affinity.enabled")
          : t("accountTab.affinity.disabled"),
      );
      await refreshUser();
    } catch (err) {
      toast.error(
        t("accountTab.affinity.saveFailed", { error: errorText(err) }),
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <Section title={t("accountTab.affinity.title")}>
      <SettingRow
        label={t("accountTab.affinity.label")}
        description={t("accountTab.affinity.description")}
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
