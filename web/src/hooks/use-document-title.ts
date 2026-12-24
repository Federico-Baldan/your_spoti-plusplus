import { useEffect } from "react";

/** Sets the tab title, with the app name after it. */
export function useDocumentTitle(title: string | undefined) {
  useEffect(() => {
    if (title) document.title = `${title} – your_spoti++`;
  }, [title]);
}
