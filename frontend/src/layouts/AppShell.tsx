import {
  ChevronsUpDownIcon,
  CompassIcon,
  FilesIcon,
  FolderLockIcon,
  GaugeIcon,
  LogOutIcon,
  SettingsIcon,
  ShieldIcon,
  UserCogIcon,
  UsersIcon,
} from "lucide-react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { toast } from "sonner";

import { useAuth, useUser } from "@/auth/context";
import { LogoMark } from "@/components/Logo";
import { StorageLedger } from "@/components/StorageLedger";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { useStorageStats } from "@/features/files/queries";
import { initials } from "@/lib/format";

interface NavItem {
  to: string;
  label: string;
  icon: typeof FilesIcon;
  end?: boolean;
  badge?: number;
}

function NavGroup({ label, items }: { label: string; items: NavItem[] }) {
  const { pathname } = useLocation();
  return (
    <SidebarGroup>
      <SidebarGroupLabel>{label}</SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>
          {items.map((item) => {
            const active = item.end ? pathname === item.to : pathname.startsWith(item.to);
            return (
              <SidebarMenuItem key={item.to}>
                <SidebarMenuButton isActive={active} tooltip={item.label} render={<NavLink to={item.to} end={item.end} />}>
                  <item.icon />
                  <span>{item.label}</span>
                </SidebarMenuButton>
                {item.badge ? <SidebarMenuBadge className="tabular">{item.badge}</SidebarMenuBadge> : null}
              </SidebarMenuItem>
            );
          })}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

function UserMenu() {
  const user = useUser();
  const { logout } = useAuth();
  const navigate = useNavigate();

  async function signOut() {
    await logout().catch(() => undefined);
    toast.success("Signed out");
    navigate("/login", { replace: true });
  }

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger render={<SidebarMenuButton size="lg" aria-label="Account menu" />}>
            <Avatar className="size-8 rounded-md">
              <AvatarFallback className="rounded-md bg-primary text-xs font-semibold text-primary-foreground">
                {initials(user.name)}
              </AvatarFallback>
            </Avatar>
            <span className="grid flex-1 text-left leading-tight">
              <span className="truncate text-sm font-medium">{user.name}</span>
              <span className="truncate text-xs text-muted-foreground">{user.email}</span>
            </span>
            <ChevronsUpDownIcon className="ml-auto size-4 text-muted-foreground" />
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top" align="start" className="min-w-56">
            <DropdownMenuGroup>
              <DropdownMenuLabel>{user.role === "admin" ? "Signed in as an admin" : "Signed in"}</DropdownMenuLabel>
              <DropdownMenuItem onClick={() => navigate("/settings")}>
                <UserCogIcon />
                Account settings
              </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={signOut}>
              <LogOutIcon />
              Sign out
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

export function AppShell() {
  const user = useUser();
  const stats = useStorageStats();

  const vault: NavItem[] = [
    { to: "/files", label: "My files", icon: FilesIcon },
    { to: "/shared", label: "Shared with me", icon: UsersIcon, badge: stats.data?.shared_with_me_count },
    { to: "/explore", label: "Public files", icon: CompassIcon },
    { to: "/settings", label: "Settings", icon: SettingsIcon },
  ];
  const admin: NavItem[] = [
    { to: "/admin", label: "Overview", icon: GaugeIcon, end: true },
    { to: "/admin/users", label: "Users", icon: ShieldIcon },
    { to: "/admin/files", label: "All files", icon: FolderLockIcon },
  ];

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" render={<NavLink to="/files" />}>
                <span className="grid size-8 place-items-center rounded-md bg-primary text-primary-foreground">
                  <LogoMark className="size-5" />
                </span>
                <span className="text-base font-semibold tracking-tight">ByteSafe</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>

        <SidebarContent>
          <NavGroup label="Vault" items={vault} />
          {user.role === "admin" && <NavGroup label="Admin" items={admin} />}
        </SidebarContent>

        <SidebarFooter>
          {stats.data && (
            <div className="px-2 pb-1 group-data-[collapsible=icon]:hidden">
              <StorageLedger
                compact
                logicalBytes={stats.data.logical_bytes}
                physicalBytes={stats.data.physical_bytes}
              />
            </div>
          )}
          <UserMenu />
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>

      <SidebarInset>
        <header className="sticky top-0 z-10 flex h-12 items-center gap-2 border-b bg-background/85 px-3 backdrop-blur">
          <SidebarTrigger />
          <div className="ml-auto">
            <ThemeToggle />
          </div>
        </header>
        <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6">
          <Outlet />
        </main>
      </SidebarInset>
    </SidebarProvider>
  );
}
