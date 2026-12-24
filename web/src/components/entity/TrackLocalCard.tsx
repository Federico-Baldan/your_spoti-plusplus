import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Heart, Undo2, X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { Section } from "@/components/Section";
import { LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { toastActionError } from "@/lib/action-errors";
import { formatNumber } from "@/lib/format";

/**
 * Local superlikes (multi-likes) and contexts (moods, situations) of one
 * song. Stored only in this app, Spotify is not changed.
 */
export function TrackLocalCard({ trackId }: { trackId: string }) {
  const { t } = useTranslation("entity");
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const local = useQuery({
    queryKey: ["track-local", trackId],
    queryFn: () => api.trackLocal(trackId),
  });
  const contexts = useQuery({
    queryKey: ["contexts"],
    queryFn: () => api.contexts(),
    staleTime: 60_000,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["track-local", trackId] });
    void qc.invalidateQueries({ queryKey: ["contexts"] });
    void qc.invalidateQueries({ queryKey: ["superlikes"] });
    void qc.invalidateQueries({ queryKey: ["context-tracks"] });
  };
  const like = useMutation({
    mutationFn: () => api.superlike(trackId),
    onSuccess: refresh,
    onError: (e) => toastActionError(e, t("trackLocal.superlikeFailed")),
  });
  const unlike = useMutation({
    mutationFn: () => api.removeSuperlike(trackId),
    onSuccess: refresh,
    onError: (e) => toastActionError(e, t("trackLocal.undoFailed")),
  });
  const addContext = useMutation({
    mutationFn: (n: string) => api.addContext(trackId, n),
    onSuccess: () => {
      setName("");
      refresh();
    },
    onError: (e) => toastActionError(e, t("trackLocal.addFailed")),
  });
  const removeContext = useMutation({
    mutationFn: (n: string) => api.removeContext(trackId, n),
    onSuccess: refresh,
    onError: (e) => toastActionError(e, t("trackLocal.removeFailed")),
  });

  const count = local.data?.superlikes ?? 0;
  const assigned = local.data?.contexts ?? [];
  const assignedNames = new Set(assigned.map((c) => c.name.toLowerCase()));
  const suggestions = (contexts.data ?? []).filter(
    (c) => !assignedNames.has(c.name.toLowerCase()),
  );
  const busy = like.isPending || unlike.isPending;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const n = name.trim();
    if (n) addContext.mutate(n);
  };

  return (
    <Section
      title={t("trackLocal.title")}
      description={t("trackLocal.description")}
    >
      {local.isLoading ? (
        <LoadingRows rows={2} />
      ) : (
        <div className="grid gap-8 md:grid-cols-2">
          <div>
            <p className="figure text-figure-lg">{formatNumber(count)}</p>
            <p className="text-meta text-muted-foreground mt-1">
              {t("trackLocal.superlikeCount", { count })}
            </p>
            <div className="mt-3 flex flex-wrap gap-2">
              <Button onClick={() => like.mutate()} disabled={busy}>
                <Heart className="size-4" aria-hidden />
                {t("trackLocal.superlike")}
              </Button>
              <Button
                variant="ghost"
                onClick={() => unlike.mutate()}
                disabled={busy || count === 0}
              >
                <Undo2 className="size-4" aria-hidden />
                {t("common:actions.undo")}
              </Button>
            </div>
          </div>
          <div>
            <h3 className="text-ui mb-2 font-semibold">
              {t("trackLocal.contexts")}
            </h3>
            {assigned.length === 0 ? (
              <p className="text-meta text-muted-foreground">
                {t("trackLocal.noContexts")}
              </p>
            ) : (
              <ul className="flex flex-wrap gap-2">
                {assigned.map((c) => (
                  <li
                    key={c.id}
                    className="border-input text-ui flex items-center gap-1 rounded-md border pl-3"
                  >
                    {c.name}
                    <button
                      type="button"
                      className="hover:bg-accent inline-flex size-10 cursor-pointer items-center justify-center rounded-md"
                      aria-label={t("trackLocal.removeContext", {
                        name: c.name,
                      })}
                      title={t("common:actions.remove")}
                      onClick={() => removeContext.mutate(c.name)}
                      disabled={removeContext.isPending}
                    >
                      <X className="size-4" aria-hidden />
                    </button>
                  </li>
                ))}
              </ul>
            )}
            <form onSubmit={submit} className="mt-3 flex flex-wrap gap-2">
              <div className="min-w-44 flex-1">
                <Input
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder={t("trackLocal.placeholder")}
                  list={`contexts-${trackId}`}
                  aria-label={t("trackLocal.addContext")}
                  maxLength={60}
                />
              </div>
              <datalist id={`contexts-${trackId}`}>
                {suggestions.map((c) => (
                  <option key={c.id} value={c.name} />
                ))}
              </datalist>
              <Button
                type="submit"
                variant="outline"
                disabled={!name.trim() || addContext.isPending}
              >
                {t("common:actions.add")}
              </Button>
            </form>
          </div>
        </div>
      )}
    </Section>
  );
}
