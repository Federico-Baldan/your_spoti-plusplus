import { useEffect, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { ArrowLeft, ListPlus, Play } from "lucide-react";
import { SpotifyCover } from "@/components/Cover";
import { OpenSpotify } from "@/components/OpenSpotify";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { usePlay } from "@/hooks/use-play";
import type { SpotifyImage } from "@/api/types";

interface Props {
  item: "artist" | "album" | "track";
  id: string;
  name: string;
  images: SpotifyImage[] | null | undefined;
  meta?: ReactNode;
  /** Opens the playlist dialog; hidden for guests. */
  playlist?: { label: string; open: () => void };
  /** More actions (not for guests). */
  actions?: ReactNode;
}

/** Back to where you came from; to the home page after a direct visit. */
function Back() {
  const { t } = useTranslation("entity");
  const navigate = useNavigate();
  return (
    <Button
      variant="ghost"
      className="text-muted-foreground -ml-3 mb-2"
      onClick={() => {
        const idx = (window.history.state as { idx?: number } | null)?.idx;
        if (idx) void navigate(-1);
        else void navigate("/");
      }}
    >
      <ArrowLeft className="size-4" aria-hidden />
      {t("back")}
    </Button>
  );
}

/** Header of the artist, album and song pages. Sets the document title. */
export function EntityHeader({
  item,
  id,
  name,
  images,
  meta,
  playlist,
  actions,
}: Props) {
  const { t } = useTranslation("entity");
  const { guest } = useApp();
  const play = usePlay();
  useEffect(() => {
    document.title = `${name} – your_spoti++`;
  }, [name]);
  return (
    <>
      <Back />
      <header className="flex flex-col gap-4 pb-10 md:flex-row md:items-end md:gap-8">
        <SpotifyCover
          item={item}
          id={id}
          name={name}
          images={images}
          size={232}
          kind={item === "artist" ? "artist" : "album"}
          linkClassName="w-full max-w-58 self-start md:self-end"
          className="aspect-square h-auto! w-full!"
        />
        <div className="min-w-0 flex-1">
          <h1 className="headline text-title md:text-display break-words hyphens-auto">
            {name}
          </h1>
          {meta && <div className="text-muted-foreground mt-2">{meta}</div>}
          <div className="mt-4 flex flex-wrap items-center gap-x-3 gap-y-2">
            {!guest && (
              <>
                <Button
                  onClick={() => void play(id, name, item)}
                  aria-label={t("common:play.playName", { name })}
                >
                  <Play className="size-4" aria-hidden />
                  {t("play")}
                </Button>
                {playlist && (
                  <Button variant="outline" onClick={playlist.open}>
                    <ListPlus className="size-4" aria-hidden />
                    {playlist.label}
                  </Button>
                )}
                {actions}
              </>
            )}
            <OpenSpotify kind={item} id={id} />
          </div>
        </div>
      </header>
    </>
  );
}
