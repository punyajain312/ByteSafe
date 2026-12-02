import {
  ChevronsUpDownIcon,
  CompassIcon,
  FilesIcon,
  FolderLockIcon,
  GaugeIcon,
  HouseIcon,
  LogOutIcon,
  SearchIcon,
  SettingsIcon,
  ShieldIcon,
  UsersIcon,
} from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { toast } from "sonner";

import { useAuth, useUser } from "@/auth/context";
import { LogoMark } from "@/components/Logo";
import { StorageLedger } from "@/components/StorageLedger";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Input } from "@/components/ui/input";
import { UserAvatar } from "@/components/UserAvatar";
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
import { useIsDemo } from "@/lib/meta";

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
            <UserAvatar name={user.name} className="rounded-lg" />
            <span className="grid flex-1 text-left leading-tight">
              <span className="truncate text-sm font-medium">{user.name}</span>
              <span className="truncate text-xs text-muted-foreground">{user.email}</span>
            </span>
            <ChevronsUpDownIcon className="ml-auto size-4 text-muted-foreground" />
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top" align="start" className="min-w-56">
            <DropdownMenuGroup>
              <DropdownMenuLabel>{user.role === "admin" ? "Signed in as an admin" : "Signed in"}</DropdownMenuLabel>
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

/**
 * Search from any page. It opens "My files" filtered to what was typed, and
 * "/" or Cmd/Ctrl+K jumps to it from the keyboard.
 */
function HeaderSearch() {
  const navigate = useNavigate();
  const input = useRef<HTMLInputElement>(null);
  const [term, setTerm] = useState("");

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const typing = e.target instanceof HTMLElement && e.target.closest("input, textarea, select, [contenteditable]");
      if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) {
        e.preventDefault();
        input.current?.focus();
        input.current?.select();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  function submit(e: FormEvent) {
    e.preventDefault();
    const q = term.trim();
    navigate(q ? `/files?q=${encodeURIComponent(q)}` : "/files");
    setTerm("");
    input.current?.blur();
  }

  return (
    <form onSubmit={submit} role="search" className="relative ml-1 w-full max-w-sm">
      <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
      <Input
        ref={input}
        type="search"
        aria-label="Search my files"
        placeholder="Search my files"
        value={term}
        onChange={(e) => setTerm(e.target.value)}
        className="h-8 bg-muted/60 pr-12 pl-8"
      />
      <kbd className="pointer-events-none absolute top-1/2 right-2 hidden -translate-y-1/2 rounded border bg-background px-1.5 font-mono text-[0.65rem] text-muted-foreground sm:block">
        /
      </kbd>
    </form>
  );
}

/** Shown to visitors using the shared sample account. */
function DemoNotice() {
  const { logout } = useAuth();
  const navigate = useNavigate();
  return (
    <div className="flex flex-wrap items-center justify-center gap-x-3 gap-y-1 border-b bg-primary-soft px-4 py-2 text-sm">
      <p>
        <span className="font-medium">You're looking around the demo account.</span> It's read-only.
      </p>
      <button
        type="button"
        className="font-medium text-primary underline-offset-4 hover:underline"
        onClick={async () => {
          await logout().catch(() => undefined);
          navigate("/signup");
        }}
      >
        Create your own account
      </button>
    </div>
  );
}

export function AppShell() {
  const user = useUser();
  const isDemo = useIsDemo(user.email);
  const stats = useStorageStats();

  const vault: NavItem[] = [
    { to: "/home", label: "Home", icon: HouseIcon },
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
              <SidebarMenuButton size="lg" render={<NavLink to="/home" />}>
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
          <HeaderSearch />
          <div className="ml-auto">
            <ThemeToggle />
          </div>
        </header>
        {isDemo && <DemoNotice />}
        <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-7 sm:px-6">
          <Outlet />
        </main>
      </SidebarInset>
    </SidebarProvider>
  );
}
