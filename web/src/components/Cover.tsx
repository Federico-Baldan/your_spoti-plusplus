import { useState } from "react";
import { Disc3, Mic2, Play } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { SpotifyImage } from "@/api/types";
import { pickImage } from "@/lib/format";
import { cn } from "@/lib/utils";
import { usePlay } from "@/hooks/use-play";
import { useApp } from "@/context/app-context";
import { Button } from "@/components/ui/button";
import { spotifyUrl, type SpotifyKind } from "@/lib/spotify-url";

interface CoverProps {
  images: SpotifyImage[] | null | undefined;
  size: number;
  /** Only decides the placeholder: artwork is always whole and square. */
  kind?: "album" | "artist";
  alt?: string;
  className?: string;
}

/** Spotify artwork, never cropped, rounded 4px (8px above 232px). */
export function Cover({
  images,
  size,
  kind = "album",
  alt = "",
  className,
}: CoverProps) {
  const src = pickImage(images, size);
  // The image that failed, not a flag: another one gets its own try.
  const [failed, setFailed] = useState<string>();
  const shape = size > 232 ? "rounded-art-lg" : "rounded-art";
  if (!src || src === failed) {
    const Icon = kind === "artist" ? Mic2 : Disc3;
    return (
      <span
        role={alt ? "img" : undefined}
        aria-label={alt || undefined}
        className={cn(
          "bg-muted text-muted-foreground inline-flex shrink-0 items-center justify-center",
          shape,
          className,
        )}
        style={{ width: size, height: size }}
      >
        <Icon style={{ width: size * 0.42, height: size * 0.42 }} aria-hidden />
      </span>
    );
  }
  return (
    <img
      src={src}
      alt={alt}
      width={size}
      height={size}
      loading="lazy"
      decoding="async"
      onError={() => setFailed(src)}
      className={cn("shrink-0 object-contain", shape, className)}
      style={{ width: size, height: size }}
    />
  );
}

/**
 * Artwork that opens its item on Spotify (the link back Spotify requires).
 * Not for places that are already a link or a button.
 */
export function SpotifyCover({
  item,
  id,
  name,
  linkClassName,
  ...props
}: Omit<CoverProps, "alt"> & {
  item: SpotifyKind;
  id: string;
  name: string;
  linkClassName?: string;
}) {
  const { t } = useTranslation("components");
  return (
    <a
      href={spotifyUrl(item, id)}
      target="_blank"
      rel="noreferrer"
      aria-label={t("cover.openSpotify", { name })}
      className={cn(
        "rounded-art inline-flex shrink-0 self-center",
        linkClassName,
      )}
    >
      <Cover {...props} />
    </a>
  );
}

/** Square play button beside artwork (POST /api/spotify/play); not for guests. */
export function PlayButton({
  trackId,
  name,
  kind = "track",
  label,
  className,
}: {
  /** Accessible name instead of the default one. */
  label?: string;
  /** Track id, or the artist or album id with that kind. */
  trackId: string;
  name?: string;
  kind?: "track" | "artist" | "album";
  className?: string;
}) {
  const { t } = useTranslation("components");
  const play = usePlay();
  const { guest } = useApp();
  if (guest) return null;
  return (
    <Button
      type="button"
      variant="outline"
      size="icon"
      className={cn("size-11", className)}
      onClick={(e) => {
        e.stopPropagation();
        void play(trackId, name, kind);
      }}
      onContextMenu={(e) => e.stopPropagation()}
      aria-label={
        label ?? (name ? t("cover.playTrack", { name }) : t("cover.play"))
      }
    >
      <Play className="size-4" aria-hidden />
    </Button>
  );
}
