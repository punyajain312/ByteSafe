import { FileArchiveIcon, FileAudioIcon, FileIcon, FileImageIcon, FileTextIcon, FileVideoIcon } from "lucide-react";

import { kindOf } from "@/lib/format";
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
  const Icon = ICONS[kindOf(mime)];
  return (
    <span
      className={cn(
        "grid size-8 shrink-0 place-items-center rounded-md bg-primary-soft text-primary [&_svg]:size-4",
        className,
      )}
      aria-hidden="true"
    >
      <Icon />
    </span>
  );
}
