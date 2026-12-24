import { useId, useState } from "react";
import { Download } from "lucide-react";
import { useTranslation } from "react-i18next";
import { apiUrl } from "@/api/client";
import { IntervalSelector } from "@/components/IntervalSelector";
import { Section } from "@/components/Section";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { resolveInterval, type IntervalDetail } from "@/lib/intervals";
import { Segmented } from "@/components/ui/segmented";
import { SettingRow } from "./parts";

/** Datasets of GET /api/export, in the order of the files. */
const DATASETS = [
  "plays",
  "streaming_history",
  "playback_events",
  "superlikes",
  "song_contexts",
  "spotify_top",
] as const;

type Dataset = (typeof DATASETS)[number];
type Format = "csv" | "json";

/** Download of the own data as a ZIP (export only, nothing to import again). */
export default function ExportPanel() {
  const { t } = useTranslation("settings");
  const [selected, setSelected] = useState<ReadonlySet<Dataset>>(
    () => new Set(DATASETS),
  );
  const [format, setFormat] = useState<Format>("csv");
  const [ip, setIp] = useState(false);
  const [range, setRange] = useState<IntervalDetail>({
    type: "userbased",
    name: "all",
  });
  const id = useId();
  const datasets = DATASETS.filter((d) => selected.has(d));

  const toggle = (d: Dataset, on: boolean) => {
    const next = new Set(selected);
    if (on) next.add(d);
    else next.delete(d);
    setSelected(next);
  };

  // Nothing for "all"; a running period stays open; the server's end is
  // exclusive, the own range includes its last moment.
  const bounds = () => {
    if (range.type === "userbased") return {};
    if (range.type === "preset")
      return {
        start: resolveInterval(range, undefined).start.toISOString(),
      };
    return {
      start: range.start.toISOString(),
      end: new Date(range.end.getTime() + 1).toISOString(),
    };
  };

  const label = (
    <>
      <Download className="size-4" aria-hidden />
      {t("accountTab.export.button")}
    </>
  );

  return (
    <Section title={t("accountTab.export.title")}>
      <p className="text-ui text-muted-foreground max-w-[65ch]">
        {t("accountTab.export.intro")}
      </p>
      <fieldset className="mt-4">
        <legend className="text-ui mb-1 font-semibold">
          {t("accountTab.export.datasets")}
        </legend>
        {DATASETS.map((d) => (
          <div key={d} className="flex min-h-11 items-center gap-3">
            <Checkbox
              id={`${id}-${d}`}
              checked={selected.has(d)}
              onCheckedChange={(v) => toggle(d, v === true)}
            />
            <Label
              htmlFor={`${id}-${d}`}
              className="flex min-h-11 flex-1 items-center font-normal"
            >
              {t(`accountTab.export.dataset.${d}`)}
            </Label>
          </div>
        ))}
      </fieldset>
      <SettingRow label={t("accountTab.export.range")} className="mt-3">
        <IntervalSelector compact value={range} onChange={setRange} />
      </SettingRow>
      <SettingRow label={t("accountTab.export.format")}>
        <Segmented<Format>
          label={t("accountTab.export.format")}
          value={format}
          onChange={setFormat}
          options={[
            { value: "csv", label: "CSV" },
            { value: "json", label: "JSON" },
          ]}
        />
      </SettingRow>
      {selected.has("streaming_history") && (
        <div className="flex min-h-11 items-center gap-3 border-t py-2">
          <Checkbox
            id={`${id}-ip`}
            checked={ip}
            onCheckedChange={(v) => setIp(v === true)}
          />
          <Label htmlFor={`${id}-ip`} className="leading-5 font-normal">
            {t("accountTab.export.ip")}
          </Label>
        </div>
      )}
      <div className="mt-4">
        {datasets.length > 0 ? (
          <Button asChild>
            <a
              href={apiUrl("/export", {
                format,
                datasets: datasets.join(","),
                ip: ip && selected.has("streaming_history") ? true : undefined,
                ...bounds(),
              })}
              download
            >
              {label}
            </a>
          </Button>
        ) : (
          <Button disabled>{label}</Button>
        )}
      </div>
    </Section>
  );
}
