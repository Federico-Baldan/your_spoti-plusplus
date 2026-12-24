import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Sparkles } from "lucide-react";
import { api } from "@/api/endpoints";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { UploadZipButton } from "@/components/reports/UploadZipButton";
import { ReportRow } from "@/components/reports/ReportCard";

export default function Reports() {
  const { t } = useTranslation("reports");
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const q = useQuery({ queryKey: ["reports"], queryFn: api.reportList });

  return (
    <>
      <PageHeader
        title={t("list.title")}
        subtitle={t("list.subtitle")}
        showInterval={false}
        actions={
          <UploadZipButton
            variant="default"
            label={t("list.uploadZip")}
            onDone={(entry) => {
              void queryClient.invalidateQueries({ queryKey: ["reports"] });
              navigate(`/reports/${encodeURIComponent(entry.id)}`);
            }}
          />
        }
      />
      <Section>
        {q.isLoading && <LoadingRows rows={4} />}
        {q.isError && (
          <ErrorState error={q.error} retry={() => void q.refetch()} />
        )}
        {q.data && q.data.length === 0 && (
          <EmptyState
            title={t("list.emptyTitle")}
            icon={<Sparkles className="size-6" aria-hidden />}
          >
            <p>{t("list.emptyText")}</p>
            <p className="mt-2">{t("list.emptyZip")}</p>
          </EmptyState>
        )}
        {q.data && q.data.length > 0 && (
          <ul className="-mt-4">
            {q.data.map((w, i) => (
              <li key={w.id} className={i === 0 ? "[&>a]:border-t-0" : ""}>
                <ReportRow entry={w} />
              </li>
            ))}
          </ul>
        )}
      </Section>
    </>
  );
}
