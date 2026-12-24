import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { MessagePage } from "@/components/MessagePage";
import { Button } from "@/components/ui/button";

export default function RegistrationsDisabled() {
  const { t } = useTranslation("layout");
  useEffect(() => {
    document.title = t("registrationsDisabled.documentTitle");
  }, [t]);
  return (
    <MessagePage
      title={t("registrationsDisabled.title")}
      action={
        <Button asChild variant="outline">
          <Link to="/login">{t("registrationsDisabled.toLogin")}</Link>
        </Button>
      }
    >
      {t("registrationsDisabled.text")}
    </MessagePage>
  );
}
