import { useTranslation } from "react-i18next";
import logoBlack from "@/assets/spotify/Full_Logo_Black_RGB.svg";
import logoWhite from "@/assets/spotify/Full_Logo_White_RGB.svg";
import { cn } from "@/lib/utils";

/** Required credit under every screen with Spotify content, with a link back. */
export function Attribution({ className }: { className?: string }) {
  const { t } = useTranslation("layout");
  return (
    <footer
      className={cn(
        "text-meta text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 border-t pt-3",
        className,
      )}
    >
      <span>{t("attribution.text")}</span>
      <a
        href="https://www.spotify.com"
        target="_blank"
        rel="noreferrer"
        aria-label={t("attribution.home")}
        className="inline-block py-3"
      >
        <img src={logoBlack} alt="" width={92} className="dark:hidden" />
        <img src={logoWhite} alt="" width={92} className="hidden dark:block" />
      </a>
    </footer>
  );
}
