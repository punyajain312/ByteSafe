import { Navigate, Outlet, useLocation } from "react-router-dom";

import { LogoMark } from "@/components/Logo";

import { useAuth } from "./context";

function Checking() {
  return (
    <div className="grid min-h-svh place-items-center" role="status" aria-label="Loading">
      <LogoMark className="size-8 animate-pulse text-primary" />
    </div>
  );
}

/** Routes that need a signed-in user. */
export function RequireAuth() {
  const { user } = useAuth();
  const location = useLocation();
  if (user === undefined) return <Checking />;
  if (user === null) return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  return <Outlet />;
}

/**
 * Routes that need an admin. This only decides what the UI shows; the API
 * checks the role again on every admin request.
 */
export function RequireAdmin() {
  const { user } = useAuth();
  if (user === undefined) return <Checking />;
  if (user?.role !== "admin") return <Navigate to="/files" replace />;
  return <Outlet />;
}

/** Sign-in and sign-up pages: skip them if already signed in. */
export function GuestOnly() {
  const { user } = useAuth();
  const location = useLocation();
  if (user === undefined) return <Checking />;
  if (user) {
    const from = (location.state as { from?: string } | null)?.from;
    return <Navigate to={from ?? "/files"} replace />;
  }
  return <Outlet />;
}
