import { GlobeIcon, LockIcon, UploadIcon, XIcon } from "lucide-react";
import { useRef, useState, type DragEvent } from "react";

import { FileGlyph } from "@/components/FileGlyph";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { formatBytes } from "@/lib/format";
import { cn } from "@/lib/utils";

type Visibility = "private" | "public";

interface Props {
  open: boolean;
  /** files chosen before the dialog opened, for example dropped on the page */
  files: File[];
  onFilesChange: (files: File[]) => void;
  maxBytes: number;
  onClose: () => void;
  onUpload: (files: File[], visibility: Visibility) => void;
}

const CHOICES: { value: Visibility; label: string; hint: string; icon: typeof LockIcon }[] = [
  { value: "private", label: "Private", hint: "Only you can open them. You can share later.", icon: LockIcon },
  { value: "public", label: "Public", hint: "Each file gets a link anyone can download from.", icon: GlobeIcon },
];

/**
 * Choose files and who can see them, then upload. The choice is made here,
 * before anything is sent, so a file is never public by accident afterwards.
 */
export function UploadDialog({ open, files, onFilesChange, maxBytes, onClose, onUpload }: Props) {
  const [visibility, setVisibility] = useState<Visibility>("private");
  const [over, setOver] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const add = (more: File[]) => onFilesChange([...files, ...more]);
  const tooBig = files.filter((f) => f.size > maxBytes).length;

  function drop(e: DragEvent) {
    e.preventDefault();
    e.stopPropagation(); // the page behind also listens for drops
    setOver(false);
    if (e.dataTransfer.files.length) add([...e.dataTransfer.files]);
  }

  function close() {
    setVisibility("private");
    onClose();
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && close()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Upload files</DialogTitle>
          <DialogDescription>Up to {formatBytes(maxBytes)} per file.</DialogDescription>
        </DialogHeader>

        <input
          ref={input}
          type="file"
          multiple
          className="sr-only"
          tabIndex={-1}
          aria-hidden="true"
          onChange={(e) => {
            if (e.target.files?.length) add([...e.target.files]);
            e.target.value = ""; // allow choosing the same file again
          }}
        />

        <button
          type="button"
          onClick={() => input.current?.click()}
          onDragOver={(e) => {
            e.preventDefault();
            setOver(true);
          }}
          onDragLeave={() => setOver(false)}
          onDrop={drop}
          className={cn(
            "grid place-items-center gap-1 rounded-xl border-2 border-dashed px-4 py-7 text-center transition-colors hover:border-primary/60 hover:bg-primary-soft focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
            over && "border-primary bg-primary-soft",
          )}
        >
          <UploadIcon className="size-5 text-primary" aria-hidden="true" />
          <span className="text-sm font-medium">{files.length ? "Add more files" : "Choose files"}</span>
          <span className="text-xs text-muted-foreground">or drop them here</span>
        </button>

        {files.length > 0 && (
          <ul className="max-h-44 divide-y overflow-y-auto rounded-lg border" aria-label="Files to upload">
            {files.map((file, i) => (
              <li key={`${file.name}-${i}`} className="flex items-center gap-3 px-3 py-2">
                <FileGlyph mime={file.type} className="size-8 rounded-md [&_svg]:size-4" />
                <div className="min-w-0 flex-1 leading-tight">
                  <p className="truncate text-sm">{file.name}</p>
                  <p className={cn("text-xs text-muted-foreground", file.size > maxBytes && "text-destructive")}>
                    {formatBytes(file.size)}
                    {file.size > maxBytes && " · too large, will be skipped"}
                  </p>
                </div>
                <Button variant="ghost" size="icon-xs" aria-label={`Remove ${file.name}`} onClick={() => onFilesChange(files.filter((_, j) => j !== i))}>
                  <XIcon />
                </Button>
              </li>
            ))}
          </ul>
        )}

        <fieldset>
          <legend className="mb-2 text-sm font-medium">Who can see these files?</legend>
          <div className="grid gap-2 sm:grid-cols-2">
            {CHOICES.map((choice) => {
              const selected = visibility === choice.value;
              return (
                <label
                  key={choice.value}
                  className={cn(
                    "flex cursor-pointer gap-3 rounded-lg border p-3 transition-colors has-focus-visible:ring-2 has-focus-visible:ring-ring",
                    selected ? (choice.value === "public" ? "border-exposed bg-exposed-soft/60" : "border-primary bg-primary-soft") : "hover:bg-muted",
                  )}
                >
                  <input
                    type="radio"
                    name="upload-visibility"
                    value={choice.value}
                    checked={selected}
                    onChange={() => setVisibility(choice.value)}
                    className="sr-only"
                  />
                  <choice.icon
                    className={cn("mt-0.5 size-4 shrink-0", selected ? (choice.value === "public" ? "text-exposed" : "text-primary") : "text-muted-foreground")}
                    aria-hidden="true"
                  />
                  <span className="grid gap-0.5">
                    <span className="text-sm font-medium">{choice.label}</span>
                    <span className="text-xs text-muted-foreground">{choice.hint}</span>
                  </span>
                </label>
              );
            })}
          </div>
        </fieldset>

        <DialogFooter>
          <Button variant="outline" onClick={close}>
            Cancel
          </Button>
          <Button
            disabled={files.length === 0 || tooBig === files.length}
            onClick={() => {
              onUpload(files, visibility);
              close();
            }}
          >
            <UploadIcon />
            {files.length === 0
              ? "Upload"
              : `Upload ${files.length} ${files.length === 1 ? "file" : "files"}${visibility === "public" ? " as public" : ""}`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
