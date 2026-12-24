import { Play } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { detailToQuery } from "@/lib/intervals";
import { GLOBAL_PREFIX } from "@/lib/share";

/** Plays the listening story of the selected period. */
export function StoryButton() {
  const { t } = useTranslation("story");
  const { intervalDetail } = useApp();
  const { pathname, search } = useLocation();
  const query = new URLSearchParams(
    detailToQuery(intervalDetail, GLOBAL_PREFIX),
  );
  return (
    <Button asChild className="min-h-11">
      <Link to={`/story?${query}`} state={{ from: pathname + search }}>
        <Play className="size-4" aria-hidden />
        {t("play")}
      </Link>
    </Button>
  );
}
