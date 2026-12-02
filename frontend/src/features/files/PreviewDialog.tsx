import { useQuery } from "@tanstack/react-query";
import { DownloadIcon, Share2Icon } from "lucide-react";

import { FileGlyph } from "@/components/FileGlyph";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { fetchBlob } from "@/lib/api";
import { formatBytes, formatDateTime, hasThumbnail, KIND_SINGULAR, kindOf } from "@/lib/format";
import type { FileItem } from "@/lib/types";

import type { FileHandlers } from "./FileActions";

// Larger files are not loaded into the dialog. Download them instead.
const PREVIEW_LIMIT = 10 * 1024 * 1024;
const TEXT_PREVIEW_CHARS = 6000;

type PreviewKind = "image" | "audio" | "pdf" | "text" | "none";

/**
 * Which files can be shown in the page. HTML and SVG are left out on purpose:
 * rendering them would run whatever script the uploader put inside. They can
 * still be read here as plain text.
 */
function previewKind(mime: string): PreviewKind {
  if (hasThumbnail(mime)) return "image";
  if (mime.startsWith("audio/")) return "audio";
  if (mime === "application/pdf") return "pdf";
  if (mime.startsWith("text/") || mime === "application/json" || mime === "application/xml" || mime === "image/svg+xml") return "text";
  return "none";
}

interface Loaded {
  url: string;
  text?: string;
  truncated?: boolean;
}

function Preview({ file }: { file: FileItem }) {
  const kind = previewKind(file.mime_type);
  const canLoad = kind !== "none" && file.size <= PREVIEW_LIMIT;
  const loaded = useQuery({
    queryKey: ["preview", file.id],
    queryFn: async ({ signal }): Promise<Loaded> => {
      const blob = await fetchBlob(`/files/${file.id}/download`, signal);
      if (kind === "text") {
        const text = await blob.slice(0, TEXT_PREVIEW_CHARS * 4).text();
        return { url: "", text: text.slice(0, TEXT_PREVIEW_CHARS), truncated: blob.size > TEXT_PREVIEW_CHARS };
      }
      // A PDF must be labelled as one for the browser's viewer to open it.
      const typed = kind === "pdf" ? new Blob([blob], { type: "application/pdf" }) : blob;
      return { url: URL.createObjectURL(typed) };
    },
    enabled: canLoad,
    staleTime: Infinity,
    gcTime: 60_000,
    retry: false,
  });

  if (canLoad && loaded.data) {
    const { url, text, truncated } = loaded.data;
    if (kind === "image") {
      return <img src={url} alt={`Preview of ${file.filename}`} className="max-h-[55vh] w-full object-contain" />;
    }
    if (kind === "pdf") {
      // <object> rather than <iframe>: where a browser has no built-in PDF
      // viewer (many phones), it shows the message inside instead of a blank box.
      return (
        // The top margin keeps the dialog's close button off the viewer's toolbar.
        <object data={url} type="application/pdf" aria-label={`Preview of ${file.filename}`} className="mt-11 h-[55vh] w-full bg-background">
          <div className="grid h-full place-items-center gap-3 px-6 py-10 text-center">
            <FileGlyph mime={file.mime_type} className="size-20 rounded-3xl [&_svg]:size-10" />
            <p className="text-sm text-muted-foreground">This browser can't show PDFs here. Download it to open.</p>
          </div>
        </object>
      );
    }
    if (kind === "audio") {
      return (
        <div className="grid w-full place-items-center gap-5 px-6 py-10">
          <FileGlyph mime={file.mime_type} className="size-20 rounded-3xl [&_svg]:size-10" />
          {/* The browser's own player: keyboard and screen-reader support come with it. */}
          <audio controls src={url} className="w-full max-w-md">
            Your browser can't play this audio file.
          </audio>
        </div>
      );
    }
    return (
      <div className="max-h-[55vh] w-full overflow-auto bg-background">
        <pre className="p-5 font-mono text-xs leading-relaxed whitespace-pre-wrap">{text}</pre>
        {truncated && <p className="border-t px-5 py-2 text-xs text-muted-foreground">Showing the beginning of the file. Download it to see the rest.</p>}
      </div>
    );
  }

  const message = !canLoad
    ? kind === "none"
      ? `${KIND_SINGULAR[kindOf(file.mime_type)]} files can't be shown here. Download it to open.`
      : `Too large to show here (over ${formatBytes(PREVIEW_LIMIT)}). Download it to open.`
    : loaded.isError
      ? "Couldn't load the preview. You can still download the file."
      : "Loading preview…";

  return (
    <div className="grid place-items-center gap-3 px-6 py-10 text-center">
      <FileGlyph mime={file.mime_type} className="size-20 rounded-3xl [&_svg]:size-10" />
      <p className="text-sm text-muted-foreground" role={loaded.isError ? "alert" : undefined}>
        {message}
      </p>
    </div>
  );
}

interface Props {
  file: FileItem | null;
  owned: boolean;
  handlers: FileHandlers;
  readOnly?: boolean;
  onClose: () => void;
}

/** A closer look at one file: its contents where they can be shown, and its details. */
export function PreviewDialog({ file, owned, handlers, readOnly, onClose }: Props) {
  return (
    <Dialog open={file !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="gap-0 overflow-hidden p-0 sm:max-w-2xl">
        {file && (
          <>
            <div className="grid min-h-56 place-items-center overflow-hidden bg-muted">
              <Preview key={file.id} file={file} />
            </div>

            <div className="grid gap-4 p-5">
              <DialogHeader>
                <DialogTitle className="pr-8 leading-snug break-words">{file.filename}</DialogTitle>
                <DialogDescription>
                  {KIND_SINGULAR[kindOf(file.mime_type)]} · {formatBytes(file.size)} · added {formatDateTime(file.created_at)}
                </DialogDescription>
              </DialogHeader>

              <dl className="grid grid-cols-[auto_1fr] items-center gap-x-6 gap-y-2 text-sm">
                <dt className="text-muted-foreground">Access</dt>
                <dd className="flex flex-wrap items-center gap-2">
                  <VisibilityBadge visibility={file.visibility} />
                  {file.visibility === "public" && (
                    <span className="text-muted-foreground">
                      {file.download_count} {file.download_count === 1 ? "download" : "downloads"}
                    </span>
                  )}
                </dd>
                {owned ? (
                  <>
                    <dt className="text-muted-foreground">Shared with</dt>
                    <dd>
                      {file.shared_with_count === 0
                        ? "Nobody"
                        : `${file.shared_with_count} ${file.shared_with_count === 1 ? "person" : "people"}`}
                    </dd>
                  </>
                ) : (
                  <>
                    <dt className="text-muted-foreground">Shared by</dt>
                    <dd>{file.shared_by ?? "The original was deleted"}</dd>
                  </>
                )}
              </dl>

              <div className="flex flex-wrap gap-2">
                <Button onClick={() => handlers.download(file)}>
                  <DownloadIcon />
                  Download
                </Button>
                {owned && !readOnly && (
                  <Button
                    variant="outline"
                    onClick={() => {
                      onClose();
                      handlers.share(file);
                    }}
                  >
                    <Share2Icon />
                    Share
                  </Button>
                )}
              </div>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
