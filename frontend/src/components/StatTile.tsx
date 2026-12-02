import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

export interface Stat {
  label: string;
  value: string;
  icon: LucideIcon;
  /** a short line under the number */
  note?: ReactNode;
  /** tints the icon with the "public" amber instead of the brand blue */
  tone?: "primary" | "exposed";
}

/**
 * A row of headline numbers in one band, separated by hairlines. One band
 * reads as a single summary; four separate cards read as four unrelated things.
 */
export function StatStrip({ stats, className }: { stats: Stat[]; className?: string }) {
  return (
    <dl className={cn("grid grid-cols-2 overflow-hidden rounded-xl border bg-card lg:grid-cols-4", className)}>
      {stats.map((stat, i) => (
        <div
          key={stat.label}
          className={cn(
            "p-4",
            // hairlines between cells: 2 columns on small screens, 4 on large
            i % 2 === 1 && "border-l",
            i >= 2 && "border-t lg:border-t-0",
            i === 2 && "lg:border-l",
          )}
        >
          <dt className="flex items-center gap-2 text-sm text-muted-foreground">
            <stat.icon className={cn("size-4", stat.tone === "exposed" ? "text-exposed" : "text-primary")} aria-hidden="true" />
            {stat.label}
          </dt>
          <dd className="mt-1.5">
            <span className="text-2xl font-semibold tracking-tight sm:text-3xl">{stat.value}</span>
            {stat.note && <span className="mt-0.5 block text-xs text-muted-foreground">{stat.note}</span>}
          </dd>
        </div>
      ))}
    </dl>
  );
}

/** "+12% vs last week", blue when it rose. */
export function Trend({ current, previous, period }: { current: number; previous: number; period: string }) {
  if (previous === 0) {
    return <>{current === 0 ? `None ${period}` : `Up from none ${period}`}</>;
  }
  const change = Math.round(((current - previous) / previous) * 100);
  return (
    <>
      <span className={cn("font-medium", change >= 0 ? "text-primary" : "text-foreground")}>
        {change >= 0 ? "+" : ""}
        {change}%
      </span>{" "}
      {period}
    </>
  );
}
