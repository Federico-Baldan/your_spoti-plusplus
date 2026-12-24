import { useSyncExternalStore, type CSSProperties } from "react";
import { Toaster } from "sonner";
import { useMediaQuery } from "@/hooks/use-media-query";

// The app's own color scheme (class on <html>), not the system's.
function useDarkClass(): boolean {
  return useSyncExternalStore(
    (changed) => {
      const obs = new MutationObserver(changed);
      obs.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ["class"],
      });
      return () => obs.disconnect();
    },
    () => document.documentElement.classList.contains("dark"),
  );
}

/** Toasts in the app's colors: bottom right, at the top on phones. */
export function AppToaster() {
  const dark = useDarkClass();
  const phone = useMediaQuery("(max-width: 39.999rem)");
  return (
    <Toaster
      theme={dark ? "dark" : "light"}
      position={phone ? "top-center" : "bottom-right"}
      closeButton
      style={
        {
          "--normal-bg": "var(--popover)",
          "--normal-text": "var(--popover-foreground)",
          "--normal-border": "var(--input)",
          "--border-radius": "var(--radius-overlay)",
          fontFamily: "var(--font-ui)",
        } as CSSProperties
      }
      toastOptions={{
        classNames: {
          success: "[&_[data-icon]]:text-good",
          error: "[&_[data-icon]]:text-bad",
          description: "!text-muted-foreground",
        },
      }}
    />
  );
}
