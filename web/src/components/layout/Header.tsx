import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router";
import { Search } from "lucide-react";
import { isMacPlatform } from "@/lib/selection";
import { cn } from "@/lib/utils";
import { AccountMenu } from "./AccountMenu";
import { Logo } from "./Logo";
import { isActiveItem, useNavSections } from "./nav";

/** Wordmark, section tabs (desktop), search and account; then the page row. */
export function Header({ onOpenSearch }: { onOpenSearch: () => void }) {
  const { t } = useTranslation("layout");
  const { pathname } = useLocation();
  const sections = useNavSections();
  const current = sections.find((s) =>
    s.items.some((i) => isActiveItem(i, pathname)),
  );

  return (
    <header>
      <div className="flex min-h-[4.25rem] items-center gap-3 border-b px-(--gutter) py-3">
        <Link to="/" className="inline-flex min-h-11 items-center">
          <Logo />
        </Link>
        <nav
          aria-label={t("nav.sections")}
          className="ml-6 hidden gap-1 lg:flex"
        >
          {sections.map((s) => (
            <Link
              key={s.key}
              to={s.items[0]!.to}
              aria-current={s === current ? "true" : undefined}
              className={cn(
                "text-ui inline-flex min-h-11 items-center rounded-md px-4 font-semibold",
                s === current
                  ? "bg-signal-fill text-signal-fill-foreground"
                  : "hover:bg-accent",
              )}
            >
              {s.label}
            </Link>
          ))}
        </nav>
        <div className="ml-auto flex items-center gap-2 lg:gap-4">
          <button
            type="button"
            onClick={onOpenSearch}
            aria-label={t("common:actions.search")}
            aria-keyshortcuts={isMacPlatform() ? "Meta+K" : "Control+K"}
            className="border-input text-muted-foreground hover:bg-accent hover:text-foreground text-ui inline-flex h-11 min-w-11 cursor-pointer items-center justify-center gap-2 rounded-md border lg:px-3"
          >
            <Search className="size-4.5 shrink-0" aria-hidden />
            <span className="hidden lg:inline" aria-hidden>
              {t("common:actions.search")}
            </span>
            <kbd
              className="ml-2 hidden rounded-md border px-2 font-sans text-xs lg:inline"
              aria-hidden
            >
              {isMacPlatform() ? "⌘" : t("common:keys.ctrl")} K
            </kbd>
          </button>
          <AccountMenu />
        </div>
      </div>
      {current && <PageRow key={current.key} items={current.items} />}
    </header>
  );
}

function PageRow({
  items,
}: {
  items: { to: string; label: string; prefix?: string }[];
}) {
  const { t } = useTranslation("layout");
  const { pathname } = useLocation();
  const ref = useRef<HTMLElement>(null);

  // Keep the current page visible in the sideways strip (not scrollIntoView:
  // that would also move the window).
  useEffect(() => {
    const strip = ref.current;
    const active = strip?.querySelector<HTMLElement>('[aria-current="page"]');
    if (!strip || !active) return;
    const left = active.offsetLeft - strip.offsetLeft;
    const hidden =
      left < strip.scrollLeft ||
      left + active.offsetWidth > strip.scrollLeft + strip.clientWidth - 40;
    if (hidden)
      strip.scrollLeft = left - (strip.clientWidth - active.offsetWidth) / 2;
  }, [pathname]);

  return (
    <nav
      ref={ref}
      aria-label={t("nav.pages")}
      className="scroll-strip relative flex gap-4 border-b px-(--gutter) whitespace-nowrap [mask-image:linear-gradient(to_right,#000_calc(100%-2rem),transparent)] after:block after:w-4 after:shrink-0 after:content-[''] lg:gap-6"
    >
      {items.map((item) => {
        const active = isActiveItem(item, pathname);
        return (
          <Link
            key={item.to}
            to={item.to}
            aria-current={active ? "page" : undefined}
            className={cn(
              "text-ui -mx-1 inline-flex min-h-11 shrink-0 items-center border-b-2 px-1 -outline-offset-2",
              active
                ? "border-signal font-semibold"
                : "text-muted-foreground hover:text-foreground border-transparent",
            )}
          >
            {item.label}
          </Link>
        );
      })}
    </nav>
  );
}
