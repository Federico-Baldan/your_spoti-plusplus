import * as React from "react";
import { cn } from "@/lib/utils";

export interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  error?: string;
}

const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className, type, error, ...props }, ref) => {
    return (
      <div className="w-full">
        <input
          type={type}
          className={cn(
            "flex min-h-11 w-full rounded-md border border-input bg-card px-3 py-2 text-base file:mr-3 file:border-0 file:bg-transparent file:text-ui file:font-semibold file:text-foreground placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-45",
            error && "border-destructive",
            className,
          )}
          ref={ref}
          {...props}
        />
        {error && <p className="mt-1 text-meta text-destructive">{error}</p>}
      </div>
    );
  },
);
Input.displayName = "Input";

export { Input };
