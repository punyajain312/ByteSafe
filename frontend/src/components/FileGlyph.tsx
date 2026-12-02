import { FileArchiveIcon, FileAudioIcon, FileIcon, FileImageIcon, FileTextIcon, FileVideoIcon } from "lucide-react";
import { kindOf } from "@/lib/format";
import { kindTone } from "@/lib/kind";
import type { FileKind } from "@/lib/types";
import { cn } from "@/lib/utils";

const ICONS: Record<FileKind, typeof FileIcon> = {
  image: FileImageIcon,
  video: FileVideoIcon,
  audio: FileAudioIcon,
  document: FileTextIcon,
  archive: FileArchiveIcon,
  other: FileIcon,
};

export function FileGlyph({ mime, className }: { mime: string; className?: string }) {
  const kind = kindOf(mime);
  const Icon = ICONS[kind];
  return (
    <span
      style={kindTone(kind)}
      className={cn("tone-soft grid size-9 shrink-0 place-items-center rounded-lg [&_svg]:size-[1.15rem]", className)}
      aria-hidden="true"
    >
      <Icon />
    </span>
  );
}
