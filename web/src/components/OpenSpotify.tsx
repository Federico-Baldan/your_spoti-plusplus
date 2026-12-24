import { useTranslation } from "react-i18next";
import iconBlack from "@/assets/spotify/Primary_Logo_Black_RGB.svg";
import iconWhite from "@/assets/spotify/Primary_Logo_White_RGB.svg";
import { spotifyUrl, type SpotifyKind } from "@/lib/spotify-url";
import { cn } from "@/lib/utils";

/**
 * "Open Spotify" with the official icon (21px at least, never recolored).
 * The capitals follow Spotify's attribution guideline.
 */
export function OpenSpotify({
  kind,
  id,
  play,
  label,
  href,
  className,
}: {
  /** A Spotify address that kind and id cannot express (Liked Songs). */
  href?: string;
  kind: SpotifyKind;
  id: string;
  /** "Play on Spotify" instead of "Open Spotify". */
  play?: boolean;
  /** Full accessible name when the list has many such links. */
  label?: string;
  className?: string;
}) {
  const { t } = useTranslation("components");
  return (
    <a
      href={href ?? spotifyUrl(kind, id)}
      target="_blank"
      rel="noreferrer"
      aria-label={label}
      className={cn(
        "text-meta inline-flex min-h-11 items-center gap-2.5 font-bold tracking-[0.05em] uppercase hover:underline",
        className,
      )}
    >
      <img
        src={iconBlack}
        alt=""
        width={21}
        height={21}
        className="dark:hidden"
      />
      <img
        src={iconWhite}
        alt=""
        width={21}
        height={21}
        className="hidden dark:block"
      />
      {play ? t("openSpotify.play") : t("openSpotify.open")}
    </a>
  );
}
