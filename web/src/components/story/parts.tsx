// What the slides are made of: the words, artwork and short rankings.
import type { ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import type { SpotifyImage } from "@/api/types";
import { Logo } from "@/components/layout/Logo";
import { pickImage } from "@/lib/format";
import { spotifyUrl, type SpotifyKind } from "@/lib/spotify-url";

/** Heading, sentence and actions on one side, the picture on the other. */
export function Layout({
  title,
  figure,
  children,
  actions,
  visual,
  as: Heading = "h2",
  brand = false,
}: {
  title: ReactNode;
  /** A very large number above the title. */
  figure?: ReactNode;
  children?: ReactNode;
  actions?: ReactNode;
  visual?: ReactNode;
  as?: "h1" | "h2";
  /** The lockup above the words: the first and the last slide. */
  brand?: boolean;
}) {
  return (
    <>
      <div className="story-say">
        {brand && <Logo className="story-brand" />}
        <Heading>
          {figure !== undefined && (
            <span className="story-huge">{figure} </span>
          )}
          {title}
        </Heading>
        {children && <p>{children}</p>}
        {actions && <div className="story-actions">{actions}</div>}
      </div>
      {visual && <div className="story-visual">{visual}</div>}
    </>
  );
}

/** A translated sentence with its <b>figures</b>. */
export function Sentence({
  k,
  values,
}: {
  k: string;
  values: Record<string, string | number>;
}) {
  return (
    <Trans ns="story" i18nKey={k} values={values} components={{ b: <b /> }} />
  );
}

function SpotifyAnchor({
  item,
  id,
  name,
  children,
}: {
  item: SpotifyKind;
  id: string;
  /** Set where the link has no text of its own. */
  name?: string;
  children: ReactNode;
}) {
  const { t } = useTranslation("components");
  return (
    <a
      href={spotifyUrl(item, id)}
      target="_blank"
      rel="noreferrer"
      aria-label={name ? t("cover.openSpotify", { name }) : undefined}
      draggable={false}
    >
      {children}
    </a>
  );
}

export interface ArtItem {
  item: SpotifyKind;
  id: string;
  name: string;
  images: SpotifyImage[] | undefined;
}

function Image({ images, size }: { images?: SpotifyImage[]; size: number }) {
  const src = pickImage(images ?? [], size);
  // Whole and square, never cropped or covered (Spotify's rules).
  return src ? (
    <img src={src} alt="" draggable={false} />
  ) : (
    <span className="story-noart" />
  );
}

/** One large cover with its link back to Spotify. */
export function Art({ art }: { art: ArtItem }) {
  const { t } = useTranslation("story");
  return (
    <figure className="story-art">
      <SpotifyAnchor item={art.item} id={art.id} name={art.name}>
        <Image images={art.images} size={420} />
      </SpotifyAnchor>
      <SpotifyAnchor item={art.item} id={art.id}>
        {t("openSpotify")}
        <span className="sr-only">: {art.name}</span>
      </SpotifyAnchor>
    </figure>
  );
}

/** Nine covers, four of fewer, or one. */
export function Mosaic({ items }: { items: ArtItem[] }) {
  const n = items.length >= 9 ? 9 : items.length >= 4 ? 4 : 1;
  return (
    <div className="story-mosaic" data-n={n}>
      {items.slice(0, n).map((a, i) => (
        <SpotifyAnchor
          key={`${a.id}-${i}`}
          item={a.item}
          id={a.id}
          name={a.name}
        >
          <Image images={a.images} size={160} />
        </SpotifyAnchor>
      ))}
    </div>
  );
}

export interface RankItem {
  id: string;
  name: string;
  /** Under the name; without it a share line. */
  sub?: string;
  /** For the share line. */
  amount: number;
  value: string;
  art?: ArtItem;
}

/** A short ranking: cover, name and figure. */
export function Ranking({ items }: { items: RankItem[] }) {
  const max = Math.max(...items.map((i) => i.amount), 1);
  return (
    <ol className="story-list">
      {items.map((x, i) => (
        <li key={x.id}>
          <span className="story-no">{i + 1}</span>
          {x.art && (
            <SpotifyAnchor item={x.art.item} id={x.art.id} name={x.art.name}>
              <Image images={x.art.images} size={64} />
            </SpotifyAnchor>
          )}
          <span className="story-name">
            {x.art ? (
              <SpotifyAnchor item={x.art.item} id={x.art.id}>
                {x.name}
              </SpotifyAnchor>
            ) : (
              <b>{x.name}</b>
            )}
            {x.sub ? (
              <small>{x.sub}</small>
            ) : (
              <span className="story-share" aria-hidden>
                <i style={{ width: `${(x.amount / max) * 100}%` }} />
              </span>
            )}
          </span>
          <b className="story-figure">{x.value}</b>
        </li>
      ))}
    </ol>
  );
}
