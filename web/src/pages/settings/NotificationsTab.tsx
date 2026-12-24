import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { NotificationSettings } from "@/api/types";
import { Section } from "@/components/Section";
import { ErrorState, LoadingRows, errorText } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { DateFormatter } from "@/lib/date";
import {
  DELIVERY_CODES,
  NOTIFICATION_EVENTS,
  PERSONAL_CATEGORIES,
  SERVER_CATEGORIES,
  type NotificationCategory,
} from "@/lib/notifications";
import { SettingRow, SettingsColumns } from "./parts";

const KEY = ["notifications"];

type Instance = NonNullable<NotificationSettings["instance"]>;

/** Notifications through the owner's Apprise (internal/notify). */
export default function NotificationsTab() {
  const { t } = useTranslation("notifications");
  const q = useQuery({ queryKey: KEY, queryFn: api.notifications });
  if (q.isLoading) return <LoadingRows rows={6} />;
  if (!q.data)
    return <ErrorState error={q.error} retry={() => void q.refetch()} />;
  const { configured, events, instance } = q.data;
  return (
    <SettingsColumns>
      {!configured && (
        <Section title={t("setup.title")}>
          <p className="text-ui max-w-[65ch] [overflow-wrap:anywhere]">
            {instance ? t("setup.admin") : t("setup.user")}
          </p>
        </Section>
      )}
      <Section title={t("mine.title")} description={t("mine.description")}>
        <Switches
          categories={PERSONAL_CATEGORIES}
          events={events}
          scope="mine"
        />
      </Section>
      {instance && (
        <Section
          title={t("server.title")}
          description={t("server.description")}
        >
          <Switches
            categories={SERVER_CATEGORIES}
            events={instance.events}
            scope="server"
          />
        </Section>
      )}
      {instance && <Delivery instance={instance} configured={configured} />}
    </SettingsColumns>
  );
}

/** One switch per event, saved at once. */
function Switches({
  categories,
  events,
  scope,
}: {
  categories: readonly NotificationCategory[];
  events: Record<string, boolean>;
  scope: "mine" | "server";
}) {
  const { t } = useTranslation("notifications");
  const queryClient = useQueryClient();
  const id = useId();
  const save = useMutation({
    mutationFn: (change: Record<string, boolean>) =>
      scope === "mine"
        ? api.saveNotificationEvents(change)
        : api.saveNotificationInstance({ events: change }),
    onMutate: (change) => {
      queryClient.setQueryData<NotificationSettings>(KEY, (old) =>
        !old
          ? old
          : scope === "mine"
            ? { ...old, events: { ...old.events, ...change } }
            : {
                ...old,
                instance: old.instance && {
                  ...old.instance,
                  events: { ...old.instance.events, ...change },
                },
              },
      );
    },
    onError: (err) => {
      toast.error(t("delivery.saveFailed", { error: errorText(err) }));
      void queryClient.invalidateQueries({ queryKey: KEY });
    },
  });
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
      {categories.map((category) => (
        <section key={category} aria-labelledby={`${id}-${category}`}>
          <h3
            id={`${id}-${category}`}
            className="text-meta text-muted-foreground border-input border-b pb-1 font-semibold"
          >
            {t(`categories.${category}`)}
          </h3>
          {NOTIFICATION_EVENTS[category].map((event) => (
            <SettingRow
              key={event}
              label={t(`events.${event}`)}
              htmlFor={`${id}-${event}`}
            >
              <Switch
                id={`${id}-${event}`}
                checked={events[event] ?? false}
                onCheckedChange={(v) => save.mutate({ [event]: v })}
              />
            </SettingRow>
          ))}
        </section>
      ))}
    </div>
  );
}

/** Delivery options of the server and the test button. */
function Delivery({
  instance,
  configured,
}: {
  instance: Instance;
  configured: boolean;
}) {
  const { t } = useTranslation("notifications");
  const queryClient = useQueryClient();
  const id = useId();
  const [form, setForm] = useState(() => ({
    tags: instance.tags,
    quietStart: instance.quietStart,
    quietEnd: instance.quietEnd,
    digestTime: instance.digestTime,
    maxPerDay: String(instance.maxPerDay),
  }));
  const [result, setResult] = useState("");
  const reason = (code: string) =>
    (DELIVERY_CODES as readonly string[]).includes(code)
      ? t(`codes.${code as (typeof DELIVERY_CODES)[number]}`)
      : code;

  const save = useMutation({
    mutationFn: () =>
      api.saveNotificationInstance({
        ...form,
        maxPerDay: Number(form.maxPerDay),
      }),
    onSuccess: () => {
      toast.success(t("delivery.saved"));
      void queryClient.invalidateQueries({ queryKey: KEY });
    },
    onError: (err) =>
      toast.error(t("delivery.saveFailed", { error: errorText(err) })),
  });
  const test = useMutation({
    mutationFn: () => api.testNotification(""),
    onMutate: () => setResult(""),
    onSuccess: (r) =>
      setResult(
        r.sent
          ? t("delivery.testSent")
          : t("delivery.testFailed", { reason: reason(r.code) }),
      ),
    onError: (err) => setResult(errorText(err)),
  });

  const field = (
    name: "quietStart" | "quietEnd" | "digestTime",
    hint?: string,
  ) => (
    <SettingRow
      label={t(`delivery.${name}`)}
      description={hint}
      htmlFor={`${id}-${name}`}
    >
      <Input
        id={`${id}-${name}`}
        type="time"
        required={name === "digestTime"}
        value={form[name]}
        onChange={(e) => setForm({ ...form, [name]: e.target.value })}
        className="w-32"
      />
    </SettingRow>
  );

  return (
    <Section
      title={t("delivery.title")}
      description={instance.mode ? t(`delivery.mode.${instance.mode}`) : ""}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        {field("quietStart", t("delivery.quietHint"))}
        {field("quietEnd")}
        {field("digestTime")}
        <SettingRow
          label={t("delivery.maxPerDay")}
          description={t("delivery.maxHint")}
          htmlFor={`${id}-max`}
        >
          <Input
            id={`${id}-max`}
            type="number"
            min={0}
            max={1000}
            required
            value={form.maxPerDay}
            onChange={(e) => setForm({ ...form, maxPerDay: e.target.value })}
            className="w-24"
          />
        </SettingRow>
        {instance.mode !== "urls" && (
          <>
            <p className="text-meta text-muted-foreground border-t py-3">
              {t("delivery.tagsHint")}
            </p>
            {[...PERSONAL_CATEGORIES, ...SERVER_CATEGORIES].map((category) => (
              <SettingRow
                key={category}
                label={t("delivery.tag", {
                  category: t(`categories.${category}`),
                })}
                htmlFor={`${id}-tag-${category}`}
              >
                <Input
                  id={`${id}-tag-${category}`}
                  value={form.tags[category] ?? ""}
                  maxLength={100}
                  autoComplete="off"
                  onChange={(e) =>
                    setForm({
                      ...form,
                      tags: { ...form.tags, [category]: e.target.value },
                    })
                  }
                  className="w-44"
                />
              </SettingRow>
            ))}
          </>
        )}
        <div className="flex flex-wrap items-center gap-2 border-t pt-3">
          <Button type="submit" disabled={save.isPending}>
            {t("delivery.save")}
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={!configured || test.isPending}
            onClick={() => test.mutate()}
          >
            {t("delivery.test")}
          </Button>
          <p role="status" className="text-ui">
            {result}
          </p>
        </div>
      </form>
      {instance.lastError && (
        <p className="text-bad text-ui mt-3">
          {t("delivery.lastError", {
            date: DateFormatter.dayMonthYear(new Date(instance.lastError.at)),
            reason: reason(instance.lastError.code),
          })}
        </p>
      )}
    </Section>
  );
}
