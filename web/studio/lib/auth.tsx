"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { api, setCsrfToken, setUnauthorizedHandler } from "./api";

export interface AuthUser {
  id: string;
  email: string;
  name: string;
  is_admin: boolean;
}

type Status = "loading" | "authed" | "anon";

interface AuthContextValue {
  status: Status;
  user: AuthUser | null;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [status, setStatus] = useState<Status>("loading");
  const [user, setUser] = useState<AuthUser | null>(null);

  const reset = useCallback(() => {
    setCsrfToken("");
    setUser(null);
    setStatus("anon");
  }, []);

  useEffect(() => {
    // A 401 from any API call resets to anon exactly once — the authed
    // layout then redirects to /login; nothing retries [S23].
    setUnauthorizedHandler(reset);
    return () => setUnauthorizedHandler(null);
  }, [reset]);

  useEffect(() => {
    let cancelled = false;
    api<{ user: AuthUser; csrf_token: string }>("GET", "/mgmt/v1/auth/me")
      .then((me) => {
        if (cancelled) return;
        setCsrfToken(me.csrf_token);
        setUser(me.user);
        setStatus("authed");
      })
      .catch(() => {
        if (!cancelled) reset();
      });
    return () => {
      cancelled = true;
    };
  }, [reset]);

  const login = useCallback(async (email: string, password: string) => {
    const res = await api<{ user: AuthUser; csrf_token: string }>("POST", "/mgmt/v1/auth/login", {
      email,
      password,
    });
    setCsrfToken(res.csrf_token);
    setUser(res.user);
    setStatus("authed");
  }, []);

  const logout = useCallback(async () => {
    try {
      await api("POST", "/mgmt/v1/auth/logout");
    } finally {
      reset();
    }
  }, [reset]);

  return <AuthContext.Provider value={{ status, user, login, logout }}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (ctx === null) throw new Error("useAuth outside AuthProvider");
  return ctx;
}
