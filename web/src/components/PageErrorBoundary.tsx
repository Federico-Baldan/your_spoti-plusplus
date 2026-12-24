import { Component, type ReactNode } from "react";
import { AlertCircle, RotateCcw } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";

function PageError() {
  const { t } = useTranslation("components");
  return (
    <div
      role="alert"
      className="text-ui flex flex-wrap items-center gap-x-4 gap-y-2 py-3"
    >
      <p className="flex min-w-0 items-start gap-2">
        <AlertCircle className="text-bad mt-0.5 size-4 shrink-0" aria-hidden />
        {t("pageError.title")}
      </p>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => window.location.reload()}
      >
        <RotateCcw className="size-4" aria-hidden />
        {t("pageError.reload")}
      </Button>
    </div>
  );
}

/**
 * Shows a message instead of a blank screen when a page throws: after an
 * upgrade the old page chunks are gone, a reload fetches the new ones.
 */
export class PageErrorBoundary extends Component<
  { path: string; children: ReactNode },
  { failed: boolean; path: string }
> {
  state = { failed: false, path: this.props.path };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  // Another page gets another chance.
  static getDerivedStateFromProps(
    props: { path: string },
    state: { path: string },
  ) {
    return props.path === state.path
      ? null
      : { failed: false, path: props.path };
  }

  render() {
    return this.state.failed ? <PageError /> : this.props.children;
  }
}
