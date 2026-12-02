import type { CSSProperties } from "react";

import { hueFor, initials } from "@/lib/format";
import { cn } from "@/lib/utils";

/** Initials on a colour picked from the person's name. */
export function UserAvatar({ name, className }: { name: string; className?: string }) {
  const style = { "--tone": `oklch(0.56 0.13 ${hueFor(name)})` } as CSSProperties;
  return (
    <span
      style={style}
      aria-hidden="true"
      className={cn("tone-soft grid size-8 shrink-0 place-items-center rounded-full text-xs font-semibold", className)}
    >
      {initials(name)}
    </span>
  );
}
