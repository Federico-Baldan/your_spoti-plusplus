import { useTranslation } from "react-i18next";
import { Navigate, useParams } from "react-router";
import { PageHeader } from "@/components/PageHeader";
import { useApp } from "@/context/app-context";
import AccountTab from "./AccountTab";
import AdminTab from "./AdminTab";
import ApiKeysTab from "./ApiKeysTab";
import McpTab from "./McpTab";
import NotificationsTab from "./NotificationsTab";
import StatisticsTab from "./StatisticsTab";

type TabKey =
  "account" | "statistics" | "notifications" | "apiKeys" | "admin" | "mcp";

const TABS: { key: TabKey; admin?: boolean }[] = [
  { key: "account" },
  { key: "statistics" },
  { key: "notifications" },
  { key: "apiKeys" },
  { key: "admin", admin: true },
  { key: "mcp", admin: true },
];

export default function Settings() {
  const { tab } = useParams();
  const { user } = useApp();
  const { t: tr } = useTranslation("settings");
  const visible = TABS.filter((t) => !t.admin || user?.admin);
  const current = visible.find((t) => t.key === tab);
  if (!current) return <Navigate to="/settings/account" replace />;

  const label = tr(`page.tabs.${current.key}`);
  return (
    <>
      {/* The tabs are the page row of the header (components/layout/nav). */}
      <PageHeader
        title={label}
        documentTitle={tr("page.documentTitle", { tab: label })}
        showInterval={false}
      />
      {current.key === "account" && <AccountTab />}
      {current.key === "statistics" && <StatisticsTab />}
      {current.key === "notifications" && <NotificationsTab />}
      {current.key === "apiKeys" && <ApiKeysTab />}
      {current.key === "admin" && <AdminTab />}
      {current.key === "mcp" && <McpTab />}
    </>
  );
}
