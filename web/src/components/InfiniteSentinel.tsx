import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { ErrorState, Spinner } from "./States";

/** Calls onVisible when scrolled into view (infinite lists). */
export function InfiniteSentinel({
  onVisible,
  loading,
  hasMore,
  error,
}: {
  onVisible: () => void;
  loading: boolean;
  hasMore: boolean;
  /** The last page failed: it is only asked again on request. */
  error: unknown;
}) {
  const failed = error != null;
  const { t } = useTranslation("components");
  const ref = useRef<HTMLDivElement>(null);
  const cb = useRef(onVisible);
  useEffect(() => {
    cb.current = onVisible;
  });

  // Re-created after each page load: a new observer reports at once if the
  // sentinel is still visible (short pages on tall screens keep loading).
  useEffect(() => {
    const el = ref.current;
    if (!el || !hasMore || loading || failed) return;
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) cb.current();
      },
      { rootMargin: "400px 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [hasMore, loading, failed]);

  if (!hasMore) return null;
  return (
    <div ref={ref} className="flex pt-4">
      {loading ? (
        <Spinner />
      ) : failed ? (
        <ErrorState error={error} retry={onVisible} className="py-0" />
      ) : (
        <Button type="button" variant="outline" onClick={onVisible}>
          {t("infiniteSentinel.loadMore")}
        </Button>
      )}
    </div>
  );
}
