import { GlobeIcon, LockIcon, UsersIcon } from "lucide-react";

import type { Visibility } from "@/lib/types";
import { cn } from "@/lib/utils";

const STYLES: Record<Visibility, { label: string; icon: typeof LockIcon; className: string }> = {
  private: { label: "Private", icon: LockIcon, className: "bg-muted text-muted-foreground" },
  // Amber is used for nothing else in the app, so "public" always stands out.
  public: { label: "Public", icon: GlobeIcon, className: "bg-exposed-soft text-exposed" },
  shared: { label: "Shared with you", icon: UsersIcon, className: "bg-primary-soft text-primary" },
};

export function VisibilityBadge({ visibility, className }: { visibility: Visibility; className?: string }) {
  const { label, icon: Icon, className: tone } = STYLES[visibility];
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-medium whitespace-nowrap",
        tone,
        className,
      )}
    >
      <Icon className="size-3" aria-hidden="true" />
      {label}
    </span>
  );
}
