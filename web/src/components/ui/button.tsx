import * as React from "react";
import { Slot } from "radix-ui";
import { cva, type VariantProps } from "class-variance-authority";

import { cn } from "@/lib/utils";

// Labels may wrap to two lines (German, Italian), so sizes are minimum heights.
const buttonVariants = cva(
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-md border border-transparent text-center text-ui font-semibold transition-colors duration-100 disabled:pointer-events-none disabled:opacity-45 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:bg-primary-hover",
        destructive:
          "border-destructive text-destructive hover:bg-destructive/10",
        // Filled destructive: only inside a confirm dialog.
        destructiveSolid:
          "bg-destructive text-destructive-foreground hover:bg-destructive/90",
        outline: "border-input hover:bg-accent",
        secondary: "border-input hover:bg-accent",
        ghost: "hover:bg-accent",
        link: "underline underline-offset-4 hover:decoration-2",
      },
      size: {
        default: "min-h-10 px-4 py-1.5 pointer-coarse:min-h-11",
        sm: "min-h-9 px-3 py-1 pointer-coarse:min-h-11",
        lg: "min-h-13 px-8 py-2 text-base",
        icon: "size-10 pointer-coarse:size-11",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export interface ButtonProps
  extends
    React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot.Root : "button";
    return (
      <Comp
        className={cn(buttonVariants({ variant, size, className }))}
        ref={ref}
        {...props}
      />
    );
  },
);
Button.displayName = "Button";

export { Button, buttonVariants };
