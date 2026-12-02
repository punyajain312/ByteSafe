import { cn } from "@/lib/utils";

/**
 * The mark is two offset blocks sharing one filled overlap: two files, one
 * stored copy.
 */
export function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" className={cn("size-6", className)} aria-hidden="true">
      <rect x="2.5" y="2.5" width="13" height="13" rx="3" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <rect x="8.5" y="8.5" width="13" height="13" rx="3" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <rect x="8.5" y="8.5" width="7" height="7" rx="1.2" fill="currentColor" />
    </svg>
  );
}

interface LogoProps {
  className?: string;
  /** Use on the brand-coloured panel, where a blue mark would vanish. */
  onBrand?: boolean;
}

export function Logo({ className, onBrand }: LogoProps) {
  return (
    <span className={cn("inline-flex items-center gap-2 font-semibold tracking-tight", className)}>
      <LogoMark className={onBrand ? undefined : "text-primary"} />
      ByteSafe
    </span>
  );
}
