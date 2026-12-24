import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { PlugZap } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { McpConnection } from "@/api/types";
import { Section } from "@/components/Section";
import {
  EmptyState,
  ErrorState,
  LoadingRows,
  errorText,
} from "@/components/States";
import { Button } from "@/components/ui/button";
import { DateFormatter, relativeTime } from "@/lib/date";
import { ConfirmDialog, CopyField, SettingsColumns } from "./parts";

export default function McpTab() {
  return (
    <SettingsColumns>
      <McpSetup />
      <McpConnections />
    </SettingsColumns>
  );
}

function Steps({ items }: { items: string[] }) {
  return (
    <ol className="text-ui text-muted-foreground list-decimal pl-5">
      {items.map((s) => (
        <li key={s}>{s}</li>
      ))}
    </ol>
  );
}

function McpSetup() {
  const { t } = useTranslation("settings");
  const url = `${window.location.origin}/mcp`;
  return (
    <Section title={t("mcpTab.setup.title")}>
      <div className="text-ui grid grid-cols-[minmax(0,1fr)] gap-4">
        <p className="text-muted-foreground">{t("mcpTab.setup.intro")}</p>
        <div className="grid gap-1.5">
          <span className="font-semibold">{t("mcpTab.setup.address")}</span>
          <CopyField value={url} label={t("mcpTab.setup.addressLabel")} />
        </div>
        <div className="grid gap-1.5">
          <h3 className="font-semibold">{t("mcpTab.setup.claudeTitle")}</h3>
          <Steps
            items={[
              t("mcpTab.setup.claudeStep1"),
              t("mcpTab.setup.claudeStep2"),
              t("mcpTab.setup.claudeStep3"),
            ]}
          />
          <p className="text-muted-foreground">
            {t("mcpTab.setup.claudeDesktop")}
          </p>
        </div>
        <div className="grid gap-1.5">
          <h3 className="font-semibold">{t("mcpTab.setup.chatgptTitle")}</h3>
          <Steps
            items={[
              t("mcpTab.setup.chatgptStep1"),
              t("mcpTab.setup.chatgptStep2"),
              t("mcpTab.setup.chatgptStep3"),
            ]}
          />
        </div>
        <p className="border-input rounded-md border px-3 py-2">
          {t("mcpTab.setup.oauthNote")}
        </p>
      </div>
    </Section>
  );
}

function McpConnections() {
  const { t } = useTranslation("settings");
  const queryClient = useQueryClient();
  const q = useQuery({
    queryKey: ["mcp-connections"],
    queryFn: api.mcpConnections,
  });
  const [toRevoke, setToRevoke] = useState<McpConnection | null>(null);
  const list = [...(q.data ?? [])].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  );

  return (
    <Section
      title={t("mcpTab.connections.title")}
      description={t("mcpTab.connections.description")}
    >
      {q.isLoading && <LoadingRows rows={3} />}
      {q.isError && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.data && list.length === 0 && (
        <EmptyState
          title={t("mcpTab.connections.emptyTitle")}
          icon={<PlugZap className="size-5" aria-hidden />}
        >
          {t("mcpTab.connections.emptyText")}
        </EmptyState>
      )}
      {list.length > 0 && (
        <ul>
          {list.map((c) => (
            <li
              key={c.id}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3"
            >
              <div className="min-w-0 flex-1 basis-48">
                <p className="text-ui truncate font-semibold">
                  {c.clientName || t("mcpTab.connections.unnamedClient")}
                </p>
                <p className="text-meta text-muted-foreground truncate">
                  {c.redirectHost}
                </p>
                <dl className="text-meta text-muted-foreground mt-1 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3">
                  <dt>{t("mcpTab.connections.connectedSince")}</dt>
                  <dd className="tabular">
                    {DateFormatter.dayMonthYear(new Date(c.createdAt))}
                  </dd>
                  <dt>{t("mcpTab.connections.lastUsed")}</dt>
                  <dd>
                    {c.lastUsedAt ? (
                      <time
                        dateTime={c.lastUsedAt}
                        title={DateFormatter.dateTime(new Date(c.lastUsedAt))}
                      >
                        {relativeTime(new Date(c.lastUsedAt))}
                      </time>
                    ) : (
                      t("mcpTab.connections.never")
                    )}
                  </dd>
                </dl>
              </div>
              <Button variant="destructive" onClick={() => setToRevoke(c)}>
                {t("mcpTab.connections.revoke")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={toRevoke !== null}
        title={t("mcpTab.connections.confirmTitle")}
        description={t("mcpTab.connections.confirmDescription", {
          name: toRevoke?.clientName || t("mcpTab.connections.thisClient"),
        })}
        confirmLabel={t("mcpTab.connections.revoke")}
        destructive
        onClose={() => setToRevoke(null)}
        onConfirm={async () => {
          if (!toRevoke) return;
          try {
            await api.revokeMcpConnection(toRevoke.id);
            toast.success(t("mcpTab.connections.revoked"));
          } catch (err) {
            toast.error(
              t("mcpTab.connections.revokeFailed", { error: errorText(err) }),
            );
          } finally {
            void queryClient.invalidateQueries({
              queryKey: ["mcp-connections"],
            });
          }
        }}
      />
    </Section>
  );
}
