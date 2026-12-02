import { useMutation, useQueryClient } from "@tanstack/react-query";
import { MoreHorizontalIcon, ShieldCheckIcon, ShieldOffIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { useUser } from "@/auth/context";
import { ConfirmDialog } from "@/components/ConfirmDialog";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { PageHeader } from "@/components/PageHeader";
import { api, errorMessage } from "@/lib/api";
import { formatBytes, formatWhen, initials } from "@/lib/format";
import type { AdminUser, Role } from "@/lib/types";

import { AdminTable } from "./AdminTable";

type Pending = { kind: "role"; user: AdminUser; role: Role } | { kind: "delete"; user: AdminUser };

export function AdminUsersPage() {
  const me = useUser();
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<Pending | null>(null);
  const refresh = () => queryClient.invalidateQueries({ queryKey: ["admin"] });

  const setRole = useMutation({
    mutationFn: ({ id, role }: { id: string; role: Role }) => api<void>(`/admin/users/${id}`, { method: "PATCH", body: { role } }),
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: (id: string) => api<void>(`/admin/users/${id}`, { method: "DELETE" }),
    onSuccess: refresh,
  });

  async function confirm() {
    if (!pending) return;
    try {
      if (pending.kind === "role") {
        await setRole.mutateAsync({ id: pending.user.id, role: pending.role });
        toast.success(pending.role === "admin" ? `${pending.user.name} is now an admin` : `${pending.user.name} is no longer an admin`);
      } else {
        await remove.mutateAsync(pending.user.id);
        toast.success(`Deleted ${pending.user.email}`);
      }
    } catch (err) {
      toast.error(errorMessage(err));
      throw err;
    }
  }

  return (
    <>
      <PageHeader title="Users" description="Every account on this server. You can't change your own role or delete your own account here." />

      <AdminTable<AdminUser> resource="users" searchLabel="Search by name or email">
        {(users) => (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>User</TableHead>
                <TableHead className="w-24">Role</TableHead>
                <TableHead className="hidden w-20 text-right sm:table-cell">Files</TableHead>
                <TableHead className="hidden w-28 text-right sm:table-cell">Storage</TableHead>
                <TableHead className="hidden w-32 lg:table-cell">Joined</TableHead>
                <TableHead className="w-10">
                  <span className="sr-only">Actions</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {users.map((user) => {
                const isMe = user.id === me.id;
                return (
                  <TableRow key={user.id}>
                    <TableCell className="max-w-0">
                      <div className="flex items-center gap-3">
                        <Avatar className="size-8">
                          <AvatarFallback className="text-xs">{initials(user.name)}</AvatarFallback>
                        </Avatar>
                        <div className="min-w-0 leading-tight">
                          <p className="truncate font-medium">
                            {user.name}
                            {isMe && <span className="font-normal text-muted-foreground"> (you)</span>}
                          </p>
                          <p className="truncate text-xs text-muted-foreground">{user.email}</p>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell>
                      {user.role === "admin" ? (
                        <span className="inline-flex items-center gap-1 rounded-md bg-primary-soft px-1.5 py-0.5 text-xs font-medium text-primary">
                          <ShieldCheckIcon className="size-3" aria-hidden="true" />
                          Admin
                        </span>
                      ) : (
                        <span className="text-sm text-muted-foreground">User</span>
                      )}
                    </TableCell>
                    <TableCell className="tabular hidden text-right text-muted-foreground sm:table-cell">{user.file_count.toLocaleString()}</TableCell>
                    <TableCell className="tabular hidden text-right text-muted-foreground sm:table-cell">{formatBytes(user.storage_bytes)}</TableCell>
                    <TableCell className="hidden text-muted-foreground lg:table-cell">{formatWhen(user.created_at)}</TableCell>
                    <TableCell>
                      {!isMe && (
                        <DropdownMenu>
                          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${user.name}`} />}>
                            <MoreHorizontalIcon />
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="min-w-48">
                            {user.role === "admin" ? (
                              <DropdownMenuItem onClick={() => setPending({ kind: "role", user, role: "user" })}>
                                <ShieldOffIcon />
                                Remove admin access
                              </DropdownMenuItem>
                            ) : (
                              <DropdownMenuItem onClick={() => setPending({ kind: "role", user, role: "admin" })}>
                                <ShieldCheckIcon />
                                Make admin
                              </DropdownMenuItem>
                            )}
                            <DropdownMenuSeparator />
                            <DropdownMenuItem variant="destructive" onClick={() => setPending({ kind: "delete", user })}>
                              <Trash2Icon />
                              Delete account
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </AdminTable>

      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => !open && setPending(null)}
        destructive={pending?.kind === "delete" || (pending?.kind === "role" && pending.role === "user")}
        title={
          pending?.kind === "delete"
            ? `Delete ${pending.user.email}?`
            : pending?.role === "admin"
              ? `Make ${pending.user.name} an admin?`
              : `Remove admin access from ${pending?.user.name}?`
        }
        description={
          pending?.kind === "delete"
            ? `This deletes the account and its ${pending.user.file_count} files. Public links to those files stop working. It can't be undone.`
            : pending?.role === "admin"
              ? "Admins can see every account and file, delete them, and make other people admins."
              : "They keep their account and files, and are signed out so the change takes effect."
        }
        confirmLabel={pending?.kind === "delete" ? "Delete account" : pending?.role === "admin" ? "Make admin" : "Remove admin access"}
        onConfirm={confirm}
      />
    </>
  );
}
