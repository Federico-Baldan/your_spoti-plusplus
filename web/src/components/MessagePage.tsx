import type { ReactNode } from "react";
import { Logo } from "@/components/layout/Logo";

/** A page without the app around it: title, one sentence, one way on. */
export function MessagePage({
  title,
  children,
  action,
}: {
  title: string;
  children?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <main className="page-frame flex min-h-dvh flex-col gap-10 py-6 lg:py-10">
      <Logo />
      <div className="border-rule my-auto max-w-xl border-t-2 pt-4">
        <h1 className="headline text-title">{title}</h1>
        {children && (
          <p className="text-muted-foreground mt-3 max-w-[48ch]">{children}</p>
        )}
        {action && <div className="mt-6">{action}</div>}
      </div>
    </main>
  );
}
