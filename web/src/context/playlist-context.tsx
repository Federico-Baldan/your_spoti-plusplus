import {
  createContext,
  useCallback,
  useContext,
  useState,
  type ReactNode,
} from "react";
import type { PlaylistContext } from "@/api/types";
import { PlaylistDialog } from "@/components/PlaylistDialog";

/** Default number of songs for top/affinity playlists. */
export const DEFAULT_PLAYLIST_NB = 50;

interface OpenOptions {
  /** Prefilled name of a new playlist. */
  suggestedName?: string;
}

interface PlaylistState {
  openPlaylist: (context: PlaylistContext, options?: OpenOptions) => void;
  /** The dialog is up. */
  open: boolean;
}

const Ctx = createContext<PlaylistState | null>(null);

export function PlaylistProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<{
    context: PlaylistContext;
    options: OpenOptions;
  } | null>(null);

  const openPlaylist = useCallback(
    (context: PlaylistContext, options: OpenOptions = {}) => {
      setState({ context, options });
    },
    [],
  );

  return (
    <Ctx.Provider value={{ openPlaylist, open: state !== null }}>
      {children}
      {state && (
        <PlaylistDialog
          key={JSON.stringify(state.context)}
          initialContext={state.context}
          suggestedName={state.options.suggestedName}
          onClose={() => setState(null)}
        />
      )}
    </Ctx.Provider>
  );
}

export function usePlaylist(): PlaylistState {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("usePlaylist outside PlaylistProvider");
  return ctx;
}
