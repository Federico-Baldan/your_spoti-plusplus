import {
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type PointerEvent,
  type ReactNode,
} from "react";
import { ChevronLeft, ChevronRight, Pause, Play, X } from "lucide-react";
import { useTranslation } from "react-i18next";
import logoBlack from "@/assets/spotify/Full_Logo_Black_RGB.svg";
import logoWhite from "@/assets/spotify/Full_Logo_White_RGB.svg";
import { useMediaQuery } from "@/hooks/use-media-query";
import { cn } from "@/lib/utils";
import type { Ground } from "./context";

/** The ink of a slide field: pale on the deep grounds, dark on the pale ones. */
export type Tone = "light" | "dark";

interface Props {
  name: string;
  period: string;
  slides: readonly { id: string; ready: boolean }[];
  index: number;
  onIndex: (index: number) => void;
  onClose: () => void;
  /** Background of the slide (a colour or a gradient) and its ink. */
  field: string;
  solid?: string;
  tone: Tone;
  /** Name of the ground: it brings its own marks and highlight. */
  ground: Ground;
  /** Something over the story (the playlist dialog) holds it. */
  blocked?: boolean;
  children: ReactNode;
}

const SWIPE = 40;
const TAP_MS = 300;
const TAP_PX = 12;
/** Where a tap turns from "back" into "on". */
const BACK_SHARE = 0.3;

const isControl = (el: EventTarget | null) =>
  el instanceof Element && el.closest("a,button") !== null;
/** A dialog over the story (the playlist one) has the keyboard. */
const dialogOpen = () => document.querySelector("[role='dialog']") !== null;

/**
 * The frame of the listening story: progress, slide, Back and Next. A slide
 * moves on by itself when its segment is full (never with reduced motion),
 * and holds while paused, pressed, hidden or in use.
 */
export function Stage({
  name,
  period,
  slides,
  index,
  onIndex,
  onClose,
  field,
  solid,
  tone,
  ground,
  blocked = false,
  children,
}: Props) {
  const { t } = useTranslation("story");
  const reduced = useMediaQuery("(prefers-reduced-motion: reduce)");
  const auto = !reduced && slides.length > 1;
  const current = slides[index];
  const [paused, setPaused] = useState(false);
  const [holding, setHolding] = useState(false);
  // Focus or pointer on a link or button of the slide.
  const [engaged, setEngaged] = useState(false);
  // What was focused or hovered is gone with its slide.
  const [seen, setSeen] = useState(current?.id);
  if (seen !== current?.id) {
    setSeen(current?.id);
    setEngaged(false);
  }
  const down = useRef<{ x: number; y: number; t: number; control: boolean }>(
    null,
  );
  const swiped = useRef(false);
  const slide = useRef<HTMLElement>(null);
  const live = useRef<HTMLParagraphElement>(null);
  const announced = useRef(current?.id);
  const held = blocked || paused || holding || engaged;

  const go = (i: number) => {
    const next = Math.max(0, Math.min(slides.length - 1, i));
    if (next !== index) onIndex(next);
  };

  const keys = useRef<(e: KeyboardEvent) => void>(() => {});
  useEffect(() => {
    keys.current = (e) => {
      // A dialog over the story closes itself first and says so.
      if (e.defaultPrevented || dialogOpen()) return;
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      if (e.key === "ArrowRight") go(index + 1);
      else if (e.key === "ArrowLeft") go(index - 1);
      else if (e.key === "Escape") onClose();
      else if (e.key === " " && !isControl(e.target)) {
        e.preventDefault();
        if (auto) setPaused((p) => !p);
      }
    };
  });
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => keys.current(e);
    const onHide = () => {
      if (document.hidden) setPaused(true);
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("visibilitychange", onHide);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("visibilitychange", onHide);
    };
  }, []);

  // Say the slide once its heading is there; not the one the story opens on.
  const ready = current?.ready;
  useEffect(() => {
    if (announced.current === current?.id) return;
    announced.current = current?.id;
    if (slide.current) slide.current.scrollTop = 0;
    const heading = slide.current?.querySelector("h1,h2")?.textContent ?? "";
    if (live.current)
      live.current.textContent = `${index + 1} / ${slides.length}. ${heading}`;
  }, [current?.id, ready, index, slides.length]);

  const onPointerDown = (e: PointerEvent) => {
    swiped.current = false;
    if (e.button > 0) return;
    const control = isControl(e.target);
    down.current = {
      x: e.clientX,
      y: e.clientY,
      t: performance.now(),
      control,
    };
    if (!control) setHolding(true);
  };
  const release = () => {
    down.current = null;
    setHolding(false);
  };
  const onPointerUp = (e: PointerEvent) => {
    const start = down.current;
    release();
    if (!start) return;
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    if (Math.abs(dx) > SWIPE && Math.abs(dx) > Math.abs(dy)) {
      // A swipe works wherever it starts, also on a cover or a link.
      swiped.current = true;
      go(index + (dx < 0 ? 1 : -1));
    } else if (
      !start.control &&
      performance.now() - start.t < TAP_MS &&
      Math.hypot(dx, dy) < TAP_PX
    ) {
      go(index + (e.clientX < window.innerWidth * BACK_SHARE ? -1 : 1));
    }
  };

  const engage = (e: { target: EventTarget }) => {
    if (isControl(e.target)) setEngaged(true);
  };
  const disengage = (e: { target: EventTarget }) => {
    if (isControl(e.target)) setEngaged(false);
  };

  return (
    <main
      className={cn("story", held && "paused", holding && "holding")}
      data-tone={tone}
      data-ground={ground}
      style={{ "--field": field, "--solid": solid ?? field } as CSSProperties}
      aria-roledescription="carousel"
      aria-label={`${name} ${period}`}
      onPointerDown={onPointerDown}
      onPointerUp={onPointerUp}
      onPointerCancel={release}
      onPointerLeave={release}
      // The click that ends a swipe must not follow the link it started on.
      onClickCapture={(e) => {
        if (!swiped.current) return;
        swiped.current = false;
        e.preventDefault();
        e.stopPropagation();
      }}
      onDragStart={(e) => e.preventDefault()}
    >
      <header className="story-head">
        <div className="story-bars" aria-hidden>
          {slides.map((s, i) => (
            <i
              key={s.id}
              className={cn(
                i < index && "done",
                i === index && "now",
                i === index &&
                  auto &&
                  s.ready &&
                  i < slides.length - 1 &&
                  "run",
              )}
              onAnimationEnd={(e) => {
                if (e.animationName === "st-fill") go(index + 1);
              }}
            />
          ))}
        </div>
        <div className="mt-2 flex items-center gap-2">
          <p className="mr-auto min-w-0 font-bold">
            {name}
            <span className="text-muted-foreground ml-2 font-normal">
              {period}
            </span>
          </p>
          {auto && (
            <button
              type="button"
              className="story-button size-11 justify-center"
              onClick={() => setPaused((p) => !p)}
              aria-label={paused ? t("controls.play") : t("controls.pause")}
            >
              {paused ? (
                <Play className="size-5" aria-hidden />
              ) : (
                <Pause className="size-5" aria-hidden />
              )}
            </button>
          )}
          <button
            type="button"
            className="story-button size-11 justify-center"
            onClick={onClose}
            aria-label={t("controls.close")}
          >
            <X className="size-5" aria-hidden />
          </button>
        </div>
      </header>

      <section
        key={current?.id}
        ref={slide}
        className={cn("story-slide", !reduced && current?.ready && "in")}
        aria-roledescription="slide"
        aria-label={`${index + 1} / ${slides.length}`}
        onFocus={engage}
        onBlur={disengage}
        onPointerOver={engage}
        onPointerOut={disengage}
      >
        {children}
      </section>

      <footer className="story-foot">
        <button
          type="button"
          className="story-button"
          disabled={index === 0}
          onClick={() => go(index - 1)}
        >
          <ChevronLeft className="size-5" aria-hidden />
          {t("controls.back")}
        </button>
        <span className="story-credit">
          <a
            href="https://www.spotify.com"
            target="_blank"
            rel="noreferrer"
            aria-label={t("controls.spotify")}
          >
            <img src={tone === "light" ? logoWhite : logoBlack} alt="" />
          </a>
          {t("controls.credit")}
        </span>
        <button
          type="button"
          className="story-button"
          disabled={index >= slides.length - 1}
          onClick={() => go(index + 1)}
        >
          {t("controls.next")}
          <ChevronRight className="size-5" aria-hidden />
        </button>
      </footer>
      <p ref={live} className="sr-only" aria-live="polite" />
    </main>
  );
}
