import { createContext, useContext } from "react";

import type { Session, User } from "@/lib/types";

export interface AuthContextValue {
  /** undefined while the app is still checking for an existing session */
  user: User | null | undefined;
  login: (email: string, password: string) => Promise<User>;
  signup: (name: string, email: string, password: string) => Promise<User>;
  logout: () => Promise<void>;
  setUser: (user: User) => void;
  /** Replaces the session after a password change. */
  replaceSession: (session: Session) => void;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}

/** For pages behind sign-in: the user is always present there. */
export function useUser(): User {
  const { user } = useAuth();
  if (!user) throw new Error("useUser called outside a protected route");
  return user;
}
