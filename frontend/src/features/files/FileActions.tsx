import { DownloadIcon, EyeIcon, LinkIcon, MoreHorizontalIcon, PencilIcon, Share2Icon, Trash2Icon } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { copyText } from "@/lib/clipboard";
import type { FileItem } from "@/lib/types";
import { cn } from "@/lib/utils";

import { shareUrl } from "./queries";

/** What a file's menu can do. The page owns the dialogs these open. */
export interface FileHandlers {
  open: (file: FileItem) => void;
  download: (file: FileItem) => void;
  share: (file: FileItem) => void;
  rename: (file: FileItem) => void;
  remove: (file: FileItem) => void;
}

interface Props {
  file: FileItem;
  /** false for copies other people shared with the caller */
  owned: boolean;
  handlers: FileHandlers;
  /** hides everything that would change the file (the demo account) */
  readOnly?: boolean;
  className?: string;
}

export function FileActions({ file, owned, handlers, readOnly, className }: Props) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${file.filename}`} className={cn(className)} />}
      >
        <MoreHorizontalIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-48">
        <DropdownMenuItem onClick={() => handlers.open(file)}>
          <EyeIcon />
          Open
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => handlers.download(file)}>
          <DownloadIcon />
          Download
        </DropdownMenuItem>
        {owned && !readOnly && (
          <DropdownMenuItem onClick={() => handlers.share(file)}>
            <Share2Icon />
            Share
          </DropdownMenuItem>
        )}
        {file.share_id && (
          <DropdownMenuItem onClick={() => copyText(shareUrl(file.share_id!), "Link copied")}>
            <LinkIcon />
            Copy public link
          </DropdownMenuItem>
        )}
        {!readOnly && (
          <>
            <DropdownMenuItem onClick={() => handlers.rename(file)}>
              <PencilIcon />
              Rename
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onClick={() => handlers.remove(file)}>
              <Trash2Icon />
              {owned ? "Delete" : "Remove from my files"}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
