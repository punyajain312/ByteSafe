import { kindOf } from "@/lib/format";
import { kindTone } from "@/lib/kind";
import { useThumbnail } from "@/lib/thumbnail";
import { cn } from "@/lib/utils";

import { FileGlyph } from "./FileGlyph";

interface Props {
  fileId: string;
  mime: string;
  /** "tile" fills its container (grid cards); "row" is the small list icon. */
  variant: "tile" | "row";
  className?: string;
}

/** A picture's preview if it has one, otherwise the icon for its type. */
export function FileThumb({ fileId, mime, variant, className }: Props) {
  const thumb = useThumbnail(fileId, mime);

  if (variant === "row") {
    return thumb.data ? (
      <img src={thumb.data} alt="" className={cn("size-9 shrink-0 rounded-lg object-cover", className)} />
    ) : (
      <FileGlyph mime={mime} className={className} />
    );
  }

  return (
    // Files without a picture get a wash of their type's colour, so a grid of
    // documents and archives is not a wall of grey. (Mixed in sRGB: mixing
    // with white in OKLCH drags every hue towards pink.)
    <div
      style={kindTone(kindOf(mime))}
      className={cn(
        "relative grid aspect-[4/3] place-items-center overflow-hidden bg-[color-mix(in_srgb,var(--tone)_10%,var(--card))]",
        className,
      )}
    >
      {thumb.data ? (
        <img src={thumb.data} alt="" className="absolute inset-0 size-full object-cover" />
      ) : (
        <FileGlyph mime={mime} className={cn("size-14 rounded-2xl [&_svg]:size-7", thumb.isFetching && "animate-pulse")} />
      )}
    </div>
  );
}
