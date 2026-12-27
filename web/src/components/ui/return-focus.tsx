import * as React from "react";

/**
 * Radix gives the focus back to its own trigger only, and most dialogs here are
 * opened from state. Put `memory` first in the content and `onCloseAutoFocus`
 * on it: the focus then returns to whatever had it before.
 */
export function useReturnFocus(then?: (event: Event) => void) {
  const opener = React.useRef<Element | null>(null);
  return {
    memory: <Remember into={opener} />,
    onCloseAutoFocus: (event: Event) => {
      then?.(event);
      const el = opener.current;
      if (event.defaultPrevented || el === document.body) return;
      if (el instanceof HTMLElement && el.isConnected) {
        event.preventDefault();
        el.focus();
      }
    },
  };
}

// Reads the focus while the content renders, before anything in it takes it.
function Remember({ into }: { into: React.RefObject<Element | null> }) {
  const [opener] = React.useState(() => document.activeElement);
  React.useLayoutEffect(() => {
    into.current = opener;
  }, [into, opener]);
  return null;
}
