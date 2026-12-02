import { lazy, Suspense } from "react";
import { Route, Routes } from "react-router-dom";

import { GuestOnly, RequireAdmin, RequireAuth } from "@/auth/guards";
import { FilesPage } from "@/features/files/FilesPage";
import { AppShell } from "@/layouts/AppShell";
import { LoginPage, SignupPage } from "@/pages/AuthPages";
import { ExplorePage } from "@/pages/ExplorePage";
import { HomePage } from "@/pages/HomePage";
import { LandingPage } from "@/pages/LandingPage";
import { NotFoundPage } from "@/pages/NotFoundPage";
import { SettingsPage } from "@/pages/SettingsPage";
import { SharedLinkPage } from "@/pages/SharedLinkPage";

// The admin pages (and the chart library they use) are downloaded only when an
// admin opens them, so everyone else gets a smaller app.
const AdminOverviewPage = lazy(() => import("@/admin/AdminOverviewPage").then((m) => ({ default: m.AdminOverviewPage })));
const AdminUsersPage = lazy(() => import("@/admin/AdminUsersPage").then((m) => ({ default: m.AdminUsersPage })));
const AdminFilesPage = lazy(() => import("@/admin/AdminFilesPage").then((m) => ({ default: m.AdminFilesPage })));

export default function App() {
  return (
    <Suspense fallback={null}>
    <Routes>
      <Route path="/" element={<LandingPage />} />
      <Route path="/s/:shareId" element={<SharedLinkPage />} />

      <Route element={<GuestOnly />}>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/signup" element={<SignupPage />} />
      </Route>

      <Route element={<RequireAuth />}>
        <Route element={<AppShell />}>
          {/* The key gives each list its own state: filters and selection
              don't carry over when switching between them. */}
          <Route path="/home" element={<HomePage />} />
          <Route path="/files" element={<FilesPage key="owned" scope="owned" />} />
          <Route path="/shared" element={<FilesPage key="shared" scope="shared" />} />
          <Route path="/explore" element={<ExplorePage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route element={<RequireAdmin />}>
            <Route path="/admin" element={<AdminOverviewPage />} />
            <Route path="/admin/users" element={<AdminUsersPage />} />
            <Route path="/admin/files" element={<AdminFilesPage />} />
          </Route>
        </Route>
      </Route>

      <Route path="*" element={<NotFoundPage />} />
    </Routes>
    </Suspense>
  );
}
