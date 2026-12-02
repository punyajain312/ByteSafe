import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

interface Props {
  label: string;
  value: string;
  icon: LucideIcon;
  /** a short line under the number */
  note?: ReactNode;
  /** tints the icon with the "public" amber instead of the brand green */
  tone?: "primary" | "exposed";
  className?: string;
}

export function StatTile({ label, value, icon: Icon, note, tone = "primary", className }: Props) {
  return (
    <div className={cn("rounded-xl border bg-card p-4", className)}>
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">{label}</p>
        <span
          className={cn(
            "grid size-8 place-items-center rounded-lg",
            tone === "exposed" ? "bg-exposed-soft text-exposed" : "bg-primary-soft text-primary",
          )}
          aria-hidden="true"
        >
          <Icon className="size-4" />
        </span>
      </div>
      <p className="tabular mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">{value}</p>
      {note && <p className="mt-1 text-xs text-muted-foreground">{note}</p>}
    </div>
  );
}

/** "+12% vs last week" in green, or the same in a muted tone when it fell. */
export function Trend({ current, previous, period }: { current: number; previous: number; period: string }) {
  if (previous === 0) {
    return <>{current === 0 ? `None ${period}` : `Up from none ${period}`}</>;
  }
  const change = Math.round(((current - previous) / previous) * 100);
  return (
    <>
      <span className={cn("tabular font-medium", change >= 0 ? "text-primary" : "text-foreground")}>
        {change >= 0 ? "+" : ""}
        {change}%
      </span>{" "}
      {period}
    </>
  );
}
