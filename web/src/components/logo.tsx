import { Feather } from "lucide-react";

import { cn } from "@lib/utils";

type LogoSize = "sm" | "md";

interface LogoProps {
  className?: string;
  size?: LogoSize;
}

const sizeClass: Record<LogoSize, string> = {
  sm: "size-9",
  md: "size-12",
};

export function Logo({ className, size = "sm" }: LogoProps) {
  return (
    <div
      className={cn(
        "relative flex shrink-0 items-center justify-center",
        sizeClass[size],
        className,
      )}
    >
      <Feather className="size-3/4! text-primary" />
    </div>
  );
}
