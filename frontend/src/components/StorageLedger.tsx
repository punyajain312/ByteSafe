import { formatBytes, percent } from "@/lib/format";
import { cn } from "@/lib/utils";

interface Props {
  /** total size of all files as users see them */
  logicalBytes: number;
  /** what is actually kept on disk */
  physicalBytes: number;
  className?: string;
  compact?: boolean;
}

/**
 * One bar, two parts: the solid part is space actually used, the hatched part
 * is space identical files would have taken if each copy were stored again.
 */
export function StorageLedger({ logicalBytes, physicalBytes, className, compact }: Props) {
  const saved = Math.max(logicalBytes - physicalBytes, 0);
  const usedPct = logicalBytes > 0 ? (physicalBytes / logicalBytes) * 100 : 0;
  const savedPct = percent(saved, logicalBytes);

  const summary =
    logicalBytes === 0
      ? "Nothing stored yet"
      : `${formatBytes(physicalBytes)} stored on disk, ${formatBytes(saved)} saved by storing identical files once`;

  return (
    <div className={cn("space-y-2", className)}>
      <div
        role="img"
        aria-label={summary}
        className={cn("flex w-full overflow-hidden rounded-full bg-muted", compact ? "h-2" : "h-2.5")}
      >
        {logicalBytes > 0 && (
          <>
            <div className="bg-primary" style={{ width: `${usedPct}%` }} />
            <div className="hatch-saved flex-1" />
          </>
        )}
      </div>
      {compact ? (
        <p className="tabular text-xs text-muted-foreground">
          {formatBytes(physicalBytes)} stored
          {saved > 0 && <span className="text-foreground"> · {savedPct}% saved</span>}
        </p>
      ) : (
        <dl className="tabular grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
          <div className="flex items-center gap-2">
            <span className="size-2.5 rounded-full bg-primary" aria-hidden="true" />
            <dt className="text-muted-foreground">Stored on disk</dt>
            <dd className="ml-auto font-medium">{formatBytes(physicalBytes)}</dd>
          </div>
          <div className="flex items-center gap-2">
            <span className="hatch-saved size-2.5 rounded-full" aria-hidden="true" />
            <dt className="text-muted-foreground">Saved by deduplication</dt>
            <dd className="ml-auto font-medium">
              {formatBytes(saved)}
              {saved > 0 && <span className="text-muted-foreground"> ({savedPct}%)</span>}
            </dd>
          </div>
        </dl>
      )}
    </div>
  );
}
