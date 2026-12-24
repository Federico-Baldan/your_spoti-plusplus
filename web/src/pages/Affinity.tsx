import { useState, type ReactNode } from "react";
import { useNavigate } from "react-router";
import { HeartHandshake, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { CollaborativeMode } from "@/api/types";
import { IntervalSelector } from "@/components/IntervalSelector";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { EmptyState, PageLoading } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { useApp } from "@/context/app-context";
import { detailToQuery, type IntervalDetail } from "@/lib/intervals";
import { cn } from "@/lib/utils";

type AffinityType = "songs" | "albums" | "artists";

// Labels and texts: affinity namespace, modes.<mode> and types.<type>.
const MODES: CollaborativeMode[] = ["minima", "average"];

const TYPES: AffinityType[] = ["songs", "albums", "artists"];

function RadioRow({
  name,
  checked,
  onChange,
  label,
  children,
}: {
  name: string;
  checked: boolean;
  onChange: () => void;
  label: string;
  children?: ReactNode;
}) {
  return (
    <label
      className={cn(
        "flex min-h-11 cursor-pointer items-start gap-3 border-t px-2 py-3 transition-colors",
        checked ? "bg-signal-soft" : "hover:bg-accent/60",
      )}
    >
      <input
        type="radio"
        name={name}
        checked={checked}
        onChange={onChange}
        className="accent-primary mt-0.5 size-4 shrink-0"
      />
      <span className="min-w-0">
        <span className="text-ui block font-semibold">{label}</span>
        {children && (
          <span className="text-meta text-muted-foreground mt-0.5 block">
            {children}
          </span>
        )}
      </span>
    </label>
  );
}

export default function Affinity() {
  const { t } = useTranslation("affinity");
  const { user, prefs, accounts } = useApp();
  const navigate = useNavigate();
  const [others, setOthers] = useState<string[]>([]);
  const [mode, setMode] = useState<CollaborativeMode>("minima");
  const [type, setType] = useState<AffinityType>("songs");
  const [detail, setDetail] = useState<IntervalDetail>({
    type: "preset",
    name: "week",
  });

  const header = (
    <PageHeader
      title={t("title")}
      subtitle={t("subtitle")}
      showInterval={false}
    />
  );

  if (!prefs || !user) {
    return (
      <>
        {header}
        <PageLoading />
      </>
    );
  }

  if (!prefs.allowAffinity) {
    return (
      <>
        {header}
        <Section>
          <EmptyState
            icon={<HeartHandshake className="size-6" />}
            title={t("disabled.title")}
          >
            {t("disabled.text")}
          </EmptyState>
        </Section>
      </>
    );
  }

  const toggle = (id: string, on: boolean) =>
    setOthers((list) => (on ? [...list, id] : list.filter((x) => x !== id)));

  const submit = () => {
    const params = new URLSearchParams({
      ids: others.join(","),
      ...detailToQuery(detail, "c"),
    });
    navigate(`/collaborative/top/${type}/${mode}?${params.toString()}`);
  };

  // Only accounts that opted in (an admin gets all of them in the list).
  const otherAccounts = accounts.filter(
    (a) => a.affinity && a.id !== user._id && a.id !== user.id,
  );

  return (
    <>
      {header}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (others.length > 0) submit();
        }}
      >
        <div className="cols cols-2">
          <Section
            title={t("people.title")}
            description={t("people.description")}
          >
            <ul>
              <li className="flex min-h-11 items-center gap-3 border-t px-2">
                <Checkbox id="aff-me" checked disabled />
                <Label htmlFor="aff-me" className="text-ui font-normal">
                  {user.username}{" "}
                  <span className="text-muted-foreground">
                    {t("people.you")}
                  </span>
                </Label>
              </li>
              {otherAccounts.map((a) => (
                <li
                  key={a.id}
                  className="hover:bg-accent/60 flex min-h-11 items-center gap-3 border-t px-2"
                >
                  <Checkbox
                    id={`aff-${a.id}`}
                    checked={others.includes(a.id)}
                    onCheckedChange={(v) => toggle(a.id, v === true)}
                  />
                  <Label
                    htmlFor={`aff-${a.id}`}
                    className="text-ui flex min-h-11 min-w-0 flex-1 cursor-pointer items-center font-normal break-words"
                  >
                    {a.username}
                  </Label>
                </li>
              ))}
            </ul>
            {otherAccounts.length === 0 && (
              <EmptyState
                icon={<Users className="size-6" />}
                title={t("noOthers.title")}
                className="border-t"
              >
                {t("noOthers.text")}
              </EmptyState>
            )}
          </Section>

          <Section title={t("calculation")}>
            <div className="grid gap-6">
              <fieldset>
                <legend className="text-ui mb-2 font-semibold">
                  {t("mode")}
                </legend>
                {MODES.map((m) => (
                  <RadioRow
                    key={m}
                    name="mode"
                    checked={mode === m}
                    onChange={() => setMode(m)}
                    label={t(`modes.${m}.label`)}
                  >
                    {t(`modes.${m}.text`)}
                  </RadioRow>
                ))}
              </fieldset>
              <fieldset>
                <legend className="text-ui mb-2 font-semibold">
                  {t("compareWhat")}
                </legend>
                {TYPES.map((value) => (
                  <RadioRow
                    key={value}
                    name="type"
                    checked={type === value}
                    onChange={() => setType(value)}
                    label={t(`types.${value}`)}
                  />
                ))}
              </fieldset>
              <div className="grid justify-items-start gap-2">
                <span className="text-ui font-semibold">{t("period")}</span>
                <IntervalSelector
                  value={detail}
                  onChange={setDetail}
                  compact
                  className="w-full max-w-xs"
                />
              </div>
            </div>
          </Section>
        </div>
        <div className="mt-8 flex flex-wrap items-center gap-x-4 gap-y-2 border-t pt-4">
          <Button type="submit" disabled={others.length === 0}>
            <HeartHandshake className="size-4" aria-hidden />
            {t("calculate")}
          </Button>
          {others.length === 0 && (
            <span className="text-meta text-muted-foreground">
              {t("chooseFirst")}
            </span>
          )}
        </div>
      </form>
    </>
  );
}
