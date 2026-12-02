import {
  ArrowDownIcon,
  ArrowUpIcon,
  GlobeIcon,
  LockIcon,
  SearchIcon,
  Trash2Icon,
  UploadIcon,
  UsersIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState, type DragEvent } from "react";
import { useSearchParams } from "react-router-dom";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/ConfirmDialog";
import { FileThumb } from "@/components/FileThumb";
import { Pagination } from "@/components/Pagination";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ViewToggle } from "@/components/ViewToggle";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { PageHeader } from "@/components/PageHeader";
import { downloadWithAuth, errorMessage } from "@/lib/api";
import { formatBytes, formatDateTime, formatWhen, KIND_LABELS } from "@/lib/format";
import { useUser } from "@/auth/context";
import { useIsDemo, useMeta } from "@/lib/meta";
import { useViewMode } from "@/lib/viewMode";
import type { FileItem } from "@/lib/types";
import { cn } from "@/lib/utils";

import { FileActions, type FileHandlers } from "./FileActions";
import { FileCard } from "./FileCard";
import { PreviewDialog } from "./PreviewDialog";
import { PAGE_SIZE, useFileMutations, useFiles, useInvalidateFiles, type FileQuery } from "./queries";
import { RenameDialog } from "./RenameDialog";
import { ShareDialog } from "./ShareDialog";
import { UploadDialog } from "./UploadDialog";
import { UploadPanel } from "./UploadPanel";
import { useUploads } from "./useUploads";

const KIND_OPTIONS = [{ value: "all", label: "All types" }, ...Object.entries(KIND_LABELS).map(([value, label]) => ({ value, label }))];
const VISIBILITY_OPTIONS = [
  { value: "all", label: "Any visibility" },
  { value: "private", label: "Private" },
  { value: "public", label: "Public" },
];

type SortKey = "name" | "size" | "date";

/** The search box updates the URL only after typing pauses. */
function useDebounced<T>(value: T, delay = 250): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return debounced;
}

function SortHeader({ label, sortKey, query, onSort, className }: {
  label: string;
  sortKey: SortKey;
  query: FileQuery;
  onSort: (key: SortKey) => void;
  className?: string;
}) {
  const active = query.sort === sortKey;
  const Arrow = query.order === "asc" ? ArrowUpIcon : ArrowDownIcon;
  return (
    <TableHead className={className} aria-sort={active ? (query.order === "asc" ? "ascending" : "descending") : "none"}>
      <button
        type="button"
        onClick={() => onSort(sortKey)}
        className={cn(
          "-mx-1 inline-flex items-center gap-1 rounded px-1 py-0.5 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
          active && "text-foreground",
        )}
      >
        {label}
        {active && <Arrow className="size-3.5" aria-hidden="true" />}
      </button>
    </TableHead>
  );
}

export function FilesPage({ scope }: { scope: "owned" | "shared" }) {
  const owned = scope === "owned";
  const [params, setParams] = useSearchParams();

  // Filters live in the URL, so a filtered view can be bookmarked and the
  // browser's back button steps through searches.
  const query: FileQuery = {
    scope,
    q: params.get("q") ?? "",
    kind: params.get("kind") ?? "",
    visibility: params.get("visibility") ?? "",
    sort: params.get("sort") ?? "date",
    order: params.get("order") ?? "desc",
    page: Math.max(Number(params.get("page")) || 1, 1),
  };

  const update = useCallback(
    (changes: Record<string, string>, resetPage = true) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          for (const [key, value] of Object.entries(changes)) {
            if (value) next.set(key, value);
            else next.delete(key);
          }
          if (resetPage) next.delete("page");
          return next;
        },
        { replace: true },
      );
    },
    [setParams],
  );

  const [search, setSearch] = useState(query.q);
  // The top-bar search changes the URL from outside this page; follow it.
  const [seenQ, setSeenQ] = useState(query.q);
  if (query.q !== seenQ) {
    setSeenQ(query.q);
    setSearch(query.q);
  }
  const debouncedSearch = useDebounced(search);
  useEffect(() => {
    if (debouncedSearch !== query.q) update({ q: debouncedSearch });
    // Only react to the debounced text, not to every URL change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedSearch]);

  const [view] = useViewMode();
  // The shared demo account can look but not change anything.
  const readOnly = useIsDemo(useUser().email);

  const meta = useMeta();
  const files = useFiles(query);
  const mutations = useFileMutations();
  const invalidate = useInvalidateFiles();
  const uploads = useUploads(invalidate, meta.max_upload_bytes);

  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [renaming, setRenaming] = useState<FileItem | null>(null);
  const [sharingId, setSharingId] = useState<string | null>(null);
  const [openId, setOpenId] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<FileItem[] | null>(null);
  const [dragging, setDragging] = useState(false);
  // Files waiting in the upload dialog; null means the dialog is closed.
  // Arriving with ?upload=1 (the Upload button on Home) opens it straight away.
  const [staged, setStaged] = useState<File[] | null>(() => (params.has("upload") && owned ? [] : null));
  useEffect(() => {
    if (params.has("upload")) update({ upload: "" }, false);
  }, [params, update]);

  const items = useMemo(() => files.data?.items ?? [], [files.data]);
  const total = files.data?.total ?? 0;
  const filtered = Boolean(query.q || query.kind || query.visibility);
  const sharing = items.find((f) => f.id === sharingId) ?? null;
  const opened = items.find((f) => f.id === openId) ?? null;

  // Drop ids from the selection once they are no longer on screen.
  useEffect(() => {
    setSelected((prev) => {
      const visible = new Set(items.map((f) => f.id));
      const next = new Set([...prev].filter((id) => visible.has(id)));
      return next.size === prev.size ? prev : next;
    });
  }, [items]);

  const selectedItems = items.filter((f) => selected.has(f.id));
  const allSelected = items.length > 0 && selectedItems.length === items.length;

  function onSort(key: SortKey) {
    const sameKey = query.sort === key;
    // First click on a column: names A to Z, but biggest and newest first.
    const order = sameKey ? (query.order === "asc" ? "desc" : "asc") : key === "name" ? "asc" : "desc";
    update({ sort: key, order });
  }

  function toggle(id: string, on: boolean) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  async function download(file: FileItem) {
    try {
      await downloadWithAuth(`/files/${file.id}/download`, file.filename);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const handlers: FileHandlers = {
    open: (file) => setOpenId(file.id),
    download: (file) => void download(file),
    share: (file) => setSharingId(file.id),
    rename: setRenaming,
    remove: (file) => setDeleting([file]),
  };

  async function bulk(action: "publish" | "unpublish") {
    try {
      const { affected } = await mutations.bulk.mutateAsync({ ids: [...selected], action });
      toast.success(action === "publish" ? `${affected} made public` : `${affected} made private`);
      setSelected(new Set());
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    try {
      if (deleting.length === 1) await mutations.remove.mutateAsync(deleting[0].id);
      else await mutations.bulk.mutateAsync({ ids: deleting.map((f) => f.id), action: "delete" });
      toast.success(deleting.length === 1 ? "Deleted" : `${deleting.length} files deleted`);
      setSelected(new Set());
    } catch (err) {
      toast.error(errorMessage(err));
      throw err;
    }
  }

  function onDrop(e: DragEvent) {
    e.preventDefault();
    setDragging(false);
    // Dropped files go to the upload dialog first, to choose who can see them.
    if (e.dataTransfer.files.length > 0) setStaged([...(staged ?? []), ...e.dataTransfer.files]);
  }

  const dropHandlers = owned && !readOnly
    ? {
        onDragOver: (e: DragEvent) => {
          if (e.dataTransfer.types.includes("Files")) {
            e.preventDefault();
            setDragging(true);
          }
        },
        onDragLeave: (e: DragEvent) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node)) setDragging(false);
        },
        onDrop,
      }
    : {};

  return (
    <div {...dropHandlers} className="relative">
      <PageHeader
        title={owned ? "My files" : "Shared with me"}
        description={
          owned
            ? "Everything you've uploaded. Identical files are stored once, however many times they're uploaded."
            : "Files other people have shared with you. Removing one here doesn't affect the owner's copy."
        }
      >
        {owned && !readOnly && (
          <Button onClick={() => setStaged([])}>
            <UploadIcon />
            Upload files
          </Button>
        )}
      </PageHeader>

      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="relative min-w-48 flex-1 sm:max-w-xs">
          <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
          <Input
            type="search"
            aria-label="Search files by name"
            placeholder="Search by name"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="pl-8"
          />
        </div>
        <Select items={KIND_OPTIONS} value={query.kind || "all"} onValueChange={(v) => update({ kind: v === "all" ? "" : String(v) })}>
          <SelectTrigger aria-label="Filter by type" className="min-w-36">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {KIND_OPTIONS.map((o) => (
              <SelectItem key={o.value} value={o.value}>
                {o.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {owned && (
          <Select
            items={VISIBILITY_OPTIONS}
            value={query.visibility || "all"}
            onValueChange={(v) => update({ visibility: v === "all" ? "" : String(v) })}
          >
            <SelectTrigger aria-label="Filter by visibility" className="min-w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {VISIBILITY_OPTIONS.map((o) => (
                <SelectItem key={o.value} value={o.value}>
                  {o.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        {filtered && (
          <Button
            variant="ghost"
            onClick={() => {
              setSearch("");
              update({ q: "", kind: "", visibility: "" });
            }}
          >
            Clear filters
          </Button>
        )}
        <ViewToggle className="ml-auto" />
      </div>

      {selectedItems.length > 0 && (
        <div className="mb-3 flex flex-wrap items-center gap-2 rounded-lg border bg-primary-soft px-3 py-2" role="region" aria-label="Actions for selected files">
          <p className="tabular text-sm font-medium">{selectedItems.length} selected</p>
          <Button variant="ghost" size="sm" className="mr-auto" onClick={() => setSelected(allSelected ? new Set() : new Set(items.map((f) => f.id)))}>
            {allSelected ? "Clear selection" : "Select all on this page"}
          </Button>
          {owned && (
            <>
              <Button variant="outline" size="sm" disabled={mutations.bulk.isPending} onClick={() => bulk("publish")}>
                <GlobeIcon />
                Make public
              </Button>
              <Button variant="outline" size="sm" disabled={mutations.bulk.isPending} onClick={() => bulk("unpublish")}>
                <LockIcon />
                Make private
              </Button>
            </>
          )}
          <Button variant="destructive" size="sm" onClick={() => setDeleting(selectedItems)}>
            <Trash2Icon />
            {owned ? "Delete" : "Remove"}
          </Button>
        </div>
      )}

      <div
        className={cn(
          "transition-opacity",
          // Rows sit straight on the page, divided by hairlines, the way a file
          // manager lists things. Only the empty state gets a box.
          !files.isPending && (files.isError || items.length === 0) && "overflow-hidden rounded-xl border bg-card",
          files.isPlaceholderData && "opacity-60",
        )}
      >
        {files.isPending ? (
          view === "grid" ? (
            <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4" role="status" aria-label="Loading files">
              {Array.from({ length: 8 }, (_, i) => (
                <Skeleton key={i} className="aspect-[4/3.6] rounded-xl" />
              ))}
            </div>
          ) : (
            <div className="space-y-px p-3" role="status" aria-label="Loading files">
              {Array.from({ length: 6 }, (_, i) => (
                <Skeleton key={i} className="h-11" />
              ))}
            </div>
          )
        ) : files.isError ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>Couldn't load your files</EmptyTitle>
              <EmptyDescription>{errorMessage(files.error)}</EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <Button variant="outline" onClick={() => files.refetch()}>
                Try again
              </Button>
            </EmptyContent>
          </Empty>
        ) : items.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">{owned ? <UploadIcon /> : <UsersIcon />}</EmptyMedia>
              <EmptyTitle>
                {filtered ? "No files match these filters" : owned ? "No files yet" : "Nothing has been shared with you"}
              </EmptyTitle>
              <EmptyDescription>
                {filtered
                  ? "Try a different search, or clear the filters."
                  : owned
                    ? readOnly
                      ? "The demo account is read-only."
                      : `Drop files anywhere on this page, or choose them from your computer. Up to ${formatBytes(meta.max_upload_bytes)} each.`
                    : "When someone shares a file with your email address, it appears here."}
              </EmptyDescription>
            </EmptyHeader>
            {owned && !filtered && !readOnly && (
              <EmptyContent>
                <Button onClick={() => setStaged([])}>
                  <UploadIcon />
                  Upload files
                </Button>
              </EmptyContent>
            )}
          </Empty>
        ) : view === "grid" ? (
          <ul className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-4">
            {items.map((file) => (
              <FileCard
                key={file.id}
                file={file}
                owned={owned}
                selected={selected.has(file.id)}
                onSelect={(on) => toggle(file.id, on)}
                handlers={handlers}
                readOnly={readOnly}
              />
            ))}
          </ul>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className={cn("w-10", readOnly && "hidden")}>
                  <Checkbox
                    aria-label="Select all files on this page"
                    checked={allSelected}
                    indeterminate={selectedItems.length > 0 && !allSelected}
                    onCheckedChange={(on) => setSelected(on ? new Set(items.map((f) => f.id)) : new Set())}
                  />
                </TableHead>
                <SortHeader label="Name" sortKey="name" query={query} onSort={onSort} />
                <SortHeader label="Size" sortKey="size" query={query} onSort={onSort} className="hidden w-24 sm:table-cell" />
                <TableHead className="hidden w-44 md:table-cell">{owned ? "Access" : "Shared by"}</TableHead>
                <SortHeader label="Added" sortKey="date" query={query} onSort={onSort} className="hidden w-32 lg:table-cell" />
                <TableHead className="w-10">
                  <span className="sr-only">Actions</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((file) => (
                <TableRow key={file.id} data-state={selected.has(file.id) ? "selected" : undefined} className="group/row">
                  <TableCell className={cn(readOnly && "hidden")}>
                    <Checkbox
                      aria-label={`Select ${file.filename}`}
                      checked={selected.has(file.id)}
                      onCheckedChange={(on) => toggle(file.id, on)}
                    />
                  </TableCell>
                  <TableCell className="max-w-0">
                    <div className="flex items-center gap-3">
                      <FileThumb fileId={file.id} mime={file.mime_type} variant="row" />
                      <div className="min-w-0">
                        <button
                          type="button"
                          onClick={() => setOpenId(file.id)}
                          title={file.filename}
                          className="block max-w-full truncate rounded font-medium hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                        >
                          {file.filename}
                        </button>
                        <p className="tabular truncate text-xs text-muted-foreground sm:hidden">
                          {formatBytes(file.size)} · {formatWhen(file.created_at)}
                        </p>
                        {file.visibility === "public" && <VisibilityBadge visibility="public" className="mt-1 md:hidden" />}
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className="tabular hidden text-muted-foreground sm:table-cell">{formatBytes(file.size)}</TableCell>
                  <TableCell className="hidden md:table-cell">
                    {owned ? (
                      <div className="flex flex-wrap items-center gap-1.5">
                        <VisibilityBadge visibility={file.visibility} />
                        {file.shared_with_count > 0 && (
                          <span className="tabular inline-flex items-center gap-1 rounded-md bg-primary-soft px-1.5 py-0.5 text-xs font-medium text-primary">
                            <UsersIcon className="size-3" aria-hidden="true" />
                            {file.shared_with_count}
                            <span className="sr-only">{file.shared_with_count === 1 ? "person has access" : "people have access"}</span>
                          </span>
                        )}
                      </div>
                    ) : (
                      <span className="text-muted-foreground">{file.shared_by ?? "Original was deleted"}</span>
                    )}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell" title={formatDateTime(file.created_at)}>
                    {formatWhen(file.created_at)}
                  </TableCell>
                  <TableCell>
                    <FileActions file={file} owned={owned} handlers={handlers} readOnly={readOnly} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>

      {total > 0 && (
        <div className="mt-3">
          <Pagination page={query.page} pageSize={PAGE_SIZE} total={total} noun="files" onPageChange={(p) => update({ page: p > 1 ? String(p) : "" }, false)} />
        </div>
      )}

      {dragging && (
        <div className="pointer-events-none absolute inset-0 z-20 grid place-items-center rounded-lg border-2 border-dashed border-primary bg-primary-soft/90">
          <p className="flex items-center gap-2 text-lg font-medium text-primary">
            <UploadIcon className="size-5" aria-hidden="true" />
            Drop to upload
          </p>
        </div>
      )}

      <PreviewDialog file={opened} owned={owned} handlers={handlers} readOnly={readOnly} onClose={() => setOpenId(null)} />
      <RenameDialog file={renaming} onClose={() => setRenaming(null)} />
      <ShareDialog file={sharing} onClose={() => setSharingId(null)} />
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        destructive
        title={
          deleting?.length === 1
            ? `${owned ? "Delete" : "Remove"} “${deleting[0].filename}”?`
            : `${owned ? "Delete" : "Remove"} ${deleting?.length ?? 0} files?`
        }
        description={
          owned
            ? "This can't be undone. Public links to these files stop working. People you shared them with keep their copies."
            : "They'll be removed from your files. The owner's copies are not affected."
        }
        confirmLabel={deleting?.length === 1 ? (owned ? "Delete file" : "Remove file") : `${owned ? "Delete" : "Remove"} ${deleting?.length ?? 0} files`}
        onConfirm={confirmDelete}
      />
      <UploadDialog
        open={staged !== null}
        files={staged ?? []}
        onFilesChange={setStaged}
        maxBytes={meta.max_upload_bytes}
        onClose={() => setStaged(null)}
        onUpload={(chosen, visibility) => uploads.add(chosen, visibility)}
      />
      <UploadPanel tasks={uploads.tasks} active={uploads.active} onCancel={uploads.cancel} onClear={uploads.clearFinished} />
    </div>
  );
}
