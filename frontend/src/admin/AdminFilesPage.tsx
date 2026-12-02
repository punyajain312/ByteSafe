import { useMutation, useQueryClient } from "@tanstack/react-query";
import { EyeOffIcon, MoreHorizontalIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/ConfirmDialog";
import { FileGlyph } from "@/components/FileGlyph";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { PageHeader } from "@/components/PageHeader";
import { api, errorMessage } from "@/lib/api";
import { formatBytes, formatWhen } from "@/lib/format";
import type { AdminFile } from "@/lib/types";

import { AdminTable } from "./AdminTable";

type Pending = { kind: "takedown" | "delete"; file: AdminFile };

export function AdminFilesPage() {
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<Pending | null>(null);
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ["admin"] }),
      queryClient.invalidateQueries({ queryKey: ["public"] }),
      queryClient.invalidateQueries({ queryKey: ["files"] }),
    ]);

  const takeDown = useMutation({
    mutationFn: (id: string) => api<void>(`/admin/files/${id}/public`, { method: "DELETE" }),
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: (id: string) => api<void>(`/admin/files/${id}`, { method: "DELETE" }),
    onSuccess: refresh,
  });

  async function confirm() {
    if (!pending) return;
    try {
      if (pending.kind === "takedown") {
        await takeDown.mutateAsync(pending.file.id);
        toast.success("Public link turned off");
      } else {
        await remove.mutateAsync(pending.file.id);
        toast.success("File deleted");
      }
    } catch (err) {
      toast.error(errorMessage(err));
      throw err;
    }
  }

  return (
    <>
      <PageHeader title="All files" description="Every file on this server. Admins can list and remove files but can't open their contents." />

      <AdminTable<AdminFile> resource="files" searchLabel="Search by file name or owner email">
        {(files) => (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Name</TableHead>
                <TableHead className="hidden w-56 md:table-cell">Owner</TableHead>
                <TableHead className="hidden w-24 text-right sm:table-cell">Size</TableHead>
                <TableHead className="w-40">Access</TableHead>
                <TableHead className="hidden w-32 lg:table-cell">Added</TableHead>
                <TableHead className="w-10">
                  <span className="sr-only">Actions</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {files.map((file) => (
                <TableRow key={file.id}>
                  <TableCell className="max-w-0">
                    <div className="flex items-center gap-3">
                      <FileGlyph mime={file.mime_type} />
                      <div className="min-w-0">
                        <p className="truncate font-medium" title={file.filename}>
                          {file.filename}
                        </p>
                        <p className="truncate text-xs text-muted-foreground md:hidden">{file.owner_email}</p>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className="hidden max-w-0 truncate text-muted-foreground md:table-cell">{file.owner_email}</TableCell>
                  <TableCell className="tabular hidden text-right text-muted-foreground sm:table-cell">{formatBytes(file.size)}</TableCell>
                  <TableCell>
                    <VisibilityBadge visibility={file.visibility} />
                    {file.visibility === "public" && (
                      <span className="tabular ml-1.5 text-xs text-muted-foreground">{file.download_count} downloads</span>
                    )}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell">{formatWhen(file.created_at)}</TableCell>
                  <TableCell>
                    <DropdownMenu>
                      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${file.filename}`} />}>
                        <MoreHorizontalIcon />
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end" className="min-w-48">
                        {file.visibility === "public" && (
                          <DropdownMenuItem onClick={() => setPending({ kind: "takedown", file })}>
                            <EyeOffIcon />
                            Turn off public link
                          </DropdownMenuItem>
                        )}
                        <DropdownMenuItem variant="destructive" onClick={() => setPending({ kind: "delete", file })}>
                          <Trash2Icon />
                          Delete file
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </AdminTable>

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => !open && setPending(null)}
        destructive
        title={pending?.kind === "takedown" ? `Turn off the public link for “${pending.file.filename}”?` : `Delete “${pending?.file.filename}”?`}
        description={
          pending?.kind === "takedown"
            ? `The link stops working at once. ${pending.file.owner_email} keeps the file, as private.`
            : `This removes the file from ${pending?.file.owner_email}'s account. It can't be undone.`
        }
        confirmLabel={pending?.kind === "takedown" ? "Turn off link" : "Delete file"}
        onConfirm={confirm}
      />
    </>
  );
}
