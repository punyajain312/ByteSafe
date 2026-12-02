import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";

import { adoptSession, api, clearSession, refreshSession, setSessionEndedHandler } from "@/lib/api";
import type { Session, User } from "@/lib/types";

import { AuthContext, type AuthContextValue } from "./context";

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const queryClient = useQueryClient();

  // On first load there is no access token in memory. Ask for one with the
  // refresh cookie; if that works the user is still signed in.
  useEffect(() => {
    let cancelled = false;
    refreshSession()
      .then((session) => !cancelled && setUser(session?.user ?? null))
      .catch(() => !cancelled && setUser(null));
    return () => {
      cancelled = true;
    };
  }, []);

  // If a request finds the session is gone, drop back to signed-out state.
  useEffect(() => {
    setSessionEndedHandler(() => {
      clearSession();
      queryClient.clear();
      setUser(null);
    });
  }, [queryClient]);

  const start = useCallback(
    (session: Session) => {
      adoptSession(session);
      // Cached data belongs to whoever was signed in before.
      queryClient.clear();
      setUser(session.user);
      return session.user;
    },
    [queryClient],
  );

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      login: async (email, password) =>
        start(await api<Session>("/auth/login", { method: "POST", body: { email, password }, auth: false })),
      signup: async (name, email, password) =>
        start(await api<Session>("/auth/signup", { method: "POST", body: { name, email, password }, auth: false })),
      logout: async () => {
        try {
          await api("/auth/logout", { method: "POST", auth: false });
        } finally {
          clearSession();
          queryClient.clear();
          setUser(null);
        }
      },
      setUser,
      replaceSession: (session) => {
        adoptSession(session);
        setUser(session.user);
      },
    }),
    [user, start, queryClient],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
