import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState, type ReactNode } from "react";
import { describe, expect, it } from "vitest";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";

// opened from state, without a Radix trigger, as most dialogs of the app are
function Opener({
  children,
}: {
  children: (open: boolean, set: (open: boolean) => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        open
      </button>
      {children(open, setOpen)}
    </>
  );
}

const inside = (
  <>
    <DialogTitle>title</DialogTitle>
    <DialogDescription>text</DialogDescription>
  </>
);

async function openAndClose() {
  const user = userEvent.setup();
  const button = screen.getByRole("button", { name: "open" });
  await user.click(button);
  await screen.findByRole("dialog");
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  return button;
}

describe("focus after a dialog closes", () => {
  it("returns to the opener of a dialog", async () => {
    render(
      <Opener>
        {(open, set) => (
          <Dialog open={open} onOpenChange={set}>
            <DialogContent>{inside}</DialogContent>
          </Dialog>
        )}
      </Opener>,
    );
    const button = await openAndClose();
    await waitFor(() => expect(button).toHaveFocus());
  });

  it("returns there also when the dialog is removed on close", async () => {
    render(
      <Opener>
        {(open, set) =>
          open && (
            <Dialog open onOpenChange={set}>
              <DialogContent>{inside}</DialogContent>
            </Dialog>
          )
        }
      </Opener>,
    );
    const button = await openAndClose();
    await waitFor(() => expect(button).toHaveFocus());
  });

  it("returns to the opener of a sheet", async () => {
    render(
      <Opener>
        {(open, set) => (
          <Sheet open={open} onOpenChange={set}>
            <SheetContent>
              <SheetTitle>title</SheetTitle>
              <SheetDescription>text</SheetDescription>
            </SheetContent>
          </Sheet>
        )}
      </Opener>,
    );
    const button = await openAndClose();
    await waitFor(() => expect(button).toHaveFocus());
  });

  it("returns there also when a field takes the focus by itself", async () => {
    render(
      <Opener>
        {(open, set) => (
          <Dialog open={open} onOpenChange={set}>
            <DialogContent>
              {inside}
              <input aria-label="name" autoFocus />
            </DialogContent>
          </Dialog>
        )}
      </Opener>,
    );
    const button = await openAndClose();
    await waitFor(() => expect(button).toHaveFocus());
  });

  it("keeps returning to a Radix trigger", async () => {
    render(
      <Dialog>
        <DialogTrigger>open</DialogTrigger>
        <DialogContent>{inside}</DialogContent>
      </Dialog>,
    );
    const button = await openAndClose();
    await waitFor(() => expect(button).toHaveFocus());
  });
});
