// The server may store the current name of a zone the browser lists only under
// an old one, so the saved zone can be missing from the browser's list.
export function zonesWithSaved(zones: string[], saved?: string | null) {
  return saved && !zones.includes(saved) ? [...zones, saved].sort() : zones;
}
