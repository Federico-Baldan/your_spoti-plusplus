import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation } from "react-router";
import { ChartNoAxesColumn, Library, ListOrdered, Menu } from "lucide-react";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";
import { isActiveItem, useNavSections } from "./nav";

const ICONS = {
  listening: ChartNoAxesColumn,
  charts: ListOrdered,
  library: Library,
} as const;

const barItem =
  "flex min-h-14 cursor-pointer flex-col items-center justify-center gap-0.5 text-xs font-semibold -outline-offset-4";

/** Phones and tablets: three sections and a menu with every page. */
export function BottomBar() {
  const { t } = useTranslation("layout");
  const { pathname } = useLocation();
  const sections = useNavSections();
  const [open, setOpen] = useState(false);

  return (
    <nav
      aria-label={t("sidebar.mainNavigation")}
      className="bg-card fixed inset-x-0 bottom-0 z-30 grid grid-flow-col auto-cols-fr border-t pb-[env(safe-area-inset-bottom)] lg:hidden"
    >
      {sections.map((s) => {
        if (s.key === "settings") return null;
        const Icon = ICONS[s.key];
        const active = s.items.some((i) => isActiveItem(i, pathname));
        return (
          <Link
            key={s.key}
            to={s.items[0]!.to}
            aria-current={active ? "true" : undefined}
            className={cn(
              barItem,
              active
                ? "shadow-[inset_0_2px_0_var(--signal)]"
                : "text-muted-foreground",
            )}
          >
            <Icon className="size-5" aria-hidden />
            {s.label}
          </Link>
        );
      })}
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-haspopup="dialog"
        aria-label={t("appShell.openNavigation")}
        className={cn(barItem, "text-muted-foreground")}
      >
        <Menu className="size-5" aria-hidden />
        {t("nav.menu")}
      </button>

      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent side="bottom" className="gap-0 px-(--gutter) pt-4 pb-8">
          <SheetTitle>{t("appShell.navigationTitle")}</SheetTitle>
          <SheetDescription className="sr-only">
            {t("appShell.navigationDescription")}
          </SheetDescription>
          <div className="columns-2 gap-x-6 pt-3 sm:columns-3">
            {sections.map((s) => (
              <div key={s.key} className="mb-4 break-inside-avoid">
                <h3 className="text-meta text-muted-foreground mb-1 font-semibold">
                  {s.label}
                </h3>
                <ul>
                  {s.items.map((item) => {
                    const active = isActiveItem(item, pathname);
                    return (
                      <li key={item.to} className="border-t">
                        <Link
                          to={item.to}
                          onClick={() => setOpen(false)}
                          aria-current={active ? "page" : undefined}
                          className={cn(
                            "text-ui flex min-h-12 items-center py-1 break-words hyphens-auto -outline-offset-2",
                            active && "border-signal border-b-2 font-semibold",
                          )}
                        >
                          {item.label}
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))}
          </div>
        </SheetContent>
      </Sheet>
    </nav>
  );
}
