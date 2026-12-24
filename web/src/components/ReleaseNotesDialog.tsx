// Overlay with the release notes (src/changelog/CHANGELOG.md, English only,
// bundled into the app). Opened from the account menu.
import Markdown, { type Components } from "react-markdown";
import { useTranslation } from "react-i18next";
import changelog from "@/changelog/CHANGELOG.md?raw";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { formatVersion } from "@/lib/format";

const components: Components = {
  // The dialog title replaces the "# Release notes" heading of the file.
  h1: () => null,
  h2: ({ node: _node, ...props }) => (
    <h2
      className="border-rule section-title text-section border-t-2 pt-4"
      {...props}
    />
  ),
  h3: ({ node: _node, ...props }) => (
    <h3 className="text-ui mt-1 font-semibold" {...props} />
  ),
  p: ({ node: _node, ...props }) => (
    <p className="text-ui text-muted-foreground" {...props} />
  ),
  ul: ({ node: _node, ...props }) => (
    <ul className="text-ui grid list-disc gap-1 pl-5" {...props} />
  ),
  a: ({ node: _node, ...props }) => (
    <a
      className="text-foreground underline underline-offset-2"
      target="_blank"
      rel="noreferrer"
      {...props}
    />
  ),
  code: ({ node: _node, ...props }) => (
    <code
      className="bg-muted rounded-md px-1 py-0.5 text-[0.85em] break-words"
      {...props}
    />
  ),
  hr: () => null,
};

export function ReleaseNotesDialog({
  open,
  onOpenChange,
  version,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Installed version as returned by /api/version. */
  version: string;
}) {
  const { t } = useTranslation("layout");
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("releaseNotes.title")}</DialogTitle>
          <DialogDescription>
            {t("releaseNotes.installed", { version: formatVersion(version) })}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-3" lang="en">
          <Markdown components={components}>{changelog}</Markdown>
        </div>
      </DialogContent>
    </Dialog>
  );
}
