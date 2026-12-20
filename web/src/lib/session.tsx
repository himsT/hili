import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  request,
  storage,
  type Account,
  type Profile,
  type Session,
  type Site,
} from "./api";

type SessionContextValue = {
  ready: boolean;
  site: Site | null;
  sessions: Session[];
  current: Session | null;
  profileId: string;
  activeProfile: Profile | null;
  login: (username: string, password: string) => Promise<void>;
  register: (username: string, password: string, email: string) => Promise<void>;
  completeSetup: (input: SetupInput) => Promise<void>;
  logout: (revokeRemote?: boolean) => void;
  switchAccount: (uid: number) => void;
  selectProfile: (id: string) => void;
  refresh: () => Promise<void>;
  setAccount: (account: Account) => void;
  setProfiles: (profiles: Profile[]) => void;
  setToken: (token: string, sessionId?: string) => void;
  reloadSite: () => Promise<void>;
};

export type SetupInput = {
  site_name: string;
  admin_username: string;
  admin_password: string;
  admin_email: string;
};

const SessionContext = createContext<SessionContextValue | null>(null);

function readSessions(): Session[] {
  try {
    const raw = localStorage.getItem(storage.sessions);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as Session[];
    return Array.isArray(parsed) ? parsed.filter((s) => s && s.token && s.account) : [];
  } catch {
    return [];
  }
}

function readUid(): number | null {
  const raw = localStorage.getItem(storage.currentUid);
  const n = raw ? Number(raw) : NaN;
  return Number.isFinite(n) ? n : null;
}

function readProfiles(): Record<string, string> {
  try {
    const raw = localStorage.getItem(storage.profiles);
    return raw ? (JSON.parse(raw) as Record<string, string>) : {};
  } catch {
    return {};
  }
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const [sessions, setSessions] = useState<Session[]>(readSessions);
  const [currentUid, setCurrentUid] = useState<number | null>(readUid);
  const [selected, setSelected] = useState<Record<string, string>>(readProfiles);
  const [site, setSite] = useState<Site | null>(null);
  const [ready, setReady] = useState(false);

  const persist = useCallback((next: Session[]) => {
    setSessions(next);
    localStorage.setItem(storage.sessions, JSON.stringify(next));
  }, []);

  const reloadSite = useCallback(async () => {
    const data = await request<Site>("/api/site");
    setSite(data);
    if (data.site_name && (!document.title || document.title === "正在载入")) {
      document.title = data.site_name;
    }
  }, []);

  const adopt = useCallback(
    (session: Session) => {
      setSessions((prev) => {
        const next = prev.filter((s) => s.account.uid !== session.account.uid);
        next.unshift(session);
        localStorage.setItem(storage.sessions, JSON.stringify(next));
        return next;
      });
      setCurrentUid(session.account.uid);
      localStorage.setItem(storage.currentUid, String(session.account.uid));
      setSelected((prev) => {
        if (prev[session.account.uid]) return prev;
        const next = { ...prev, [session.account.uid]: session.default_profile_id };
        localStorage.setItem(storage.profiles, JSON.stringify(next));
        return next;
      });
    },
    [],
  );

  const current = useMemo(
    () => sessions.find((s) => s.account.uid === currentUid) ?? null,
    [sessions, currentUid],
  );

  const profileId = useMemo(() => {
    if (!current) return "";
    const picked = selected[current.account.uid];
    if (picked && current.profiles.some((p) => p.id === picked)) return picked;
    return current.default_profile_id;
  }, [current, selected]);

  const activeProfile = useMemo(
    () => current?.profiles.find((p) => p.id === profileId) ?? null,
    [current, profileId],
  );

  const refresh = useCallback(async () => {
    if (!current) return;
    try {
      const data = await request<{
        account: Account;
        profiles: Profile[];
        default_profile_id: string;
      }>("/api/me", { token: current.token, profileId });
      setSessions((prev) => {
        const next = prev.map((s) =>
          s.account.uid === current.account.uid
            ? { ...s, account: data.account, profiles: data.profiles, default_profile_id: data.default_profile_id }
            : s,
        );
        localStorage.setItem(storage.sessions, JSON.stringify(next));
        return next;
      });
    } catch (err) {
      const status = (err as { status?: number }).status;
      if (status === 401) {
        const next = sessions.filter((s) => s.account.uid !== current.account.uid);
        persist(next);
        const fallback = next[0]?.account.uid ?? null;
        setCurrentUid(fallback);
        if (fallback) localStorage.setItem(storage.currentUid, String(fallback));
        else localStorage.removeItem(storage.currentUid);
      }
    }
  }, [current, profileId, sessions, persist]);

  useEffect(() => {
    let alive = true;
    (async () => {
      await Promise.all([
        reloadSite().catch(() => undefined),
        current ? refresh() : Promise.resolve(),
      ]);
      if (alive) setReady(true);
    })();
    return () => {
      alive = false;
    };
    // Runs once on mount; refresh has its own guards.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const login = useCallback(
    async (username: string, password: string) => {
      const session = await request<Session>("/api/auth/login", {
        method: "POST",
        body: { username, password },
      });
      adopt(session);
    },
    [adopt],
  );

  const register = useCallback(
    async (username: string, password: string, email: string) => {
      const session = await request<Session>("/api/auth/register", {
        method: "POST",
        body: { username, password, email },
      });
      adopt(session);
    },
    [adopt],
  );

  const completeSetup = useCallback(
    async (input: SetupInput) => {
      const session = await request<Session>("/api/setup", {
        method: "POST",
        body: input,
      });
      adopt(session);
      await reloadSite();
    },
    [adopt, reloadSite],
  );

  useEffect(() => {
    const onUnauthorized = (event: Event) => {
      const token = (event as CustomEvent<{ token?: string }>).detail?.token;
      if (!token) return;
      const removed = sessions.find((s) => s.token === token);
      if (!removed) return;
      const next = sessions.filter((s) => s.token !== token);
      persist(next);
      if (currentUid === removed.account.uid) {
        const fallback = next[0]?.account.uid ?? null;
        setCurrentUid(fallback);
        if (fallback) localStorage.setItem(storage.currentUid, String(fallback));
        else localStorage.removeItem(storage.currentUid);
      }
      try {
        sessionStorage.setItem("hili.auth_notice.v1", "登录已过期，请重新登录");
      } catch {
        // private mode may block storage
      }
    };
    window.addEventListener("hili:unauthorized", onUnauthorized);
    return () => window.removeEventListener("hili:unauthorized", onUnauthorized);
  }, [sessions, currentUid, persist]);

  const logout = useCallback((revokeRemote = true) => {
    if (!current) return;
    if (revokeRemote && current.session_id) {
      // Best effort: revoke the current server session so a copied token stops
      // working after logout. Local state is cleared immediately either way.
      void fetch(`/api/me/sessions/${encodeURIComponent(current.session_id)}`, {
        method: "DELETE",
        headers: {
          Accept: "application/json",
          Authorization: `Bearer ${current.token}`,
          ...(profileId ? { "X-Profile-Id": profileId } : {}),
        },
        keepalive: true,
      }).catch(() => undefined);
    }
    const next = sessions.filter((s) => s.account.uid !== current.account.uid);
    persist(next);
    const fallback = next[0]?.account.uid ?? null;
    setCurrentUid(fallback);
    if (fallback) localStorage.setItem(storage.currentUid, String(fallback));
    else localStorage.removeItem(storage.currentUid);
  }, [current, profileId, sessions, persist]);

  const switchAccount = useCallback((uid: number) => {
    setCurrentUid(uid);
    localStorage.setItem(storage.currentUid, String(uid));
  }, []);

  const selectProfile = useCallback(
    (id: string) => {
      if (!current) return;
      setSelected((prev) => {
        const next = { ...prev, [current.account.uid]: id };
        localStorage.setItem(storage.profiles, JSON.stringify(next));
        return next;
      });
    },
    [current],
  );

  const setAccount = useCallback(
    (account: Account) => {
      if (!current) return;
      setSessions((prev) => {
        const next = prev.map((s) =>
          s.account.uid === current.account.uid ? { ...s, account } : s,
        );
        localStorage.setItem(storage.sessions, JSON.stringify(next));
        return next;
      });
    },
    [current],
  );

  const setProfiles = useCallback(
    (profiles: Profile[]) => {
      if (!current) return;
      setSessions((prev) => {
        const next = prev.map((s) =>
          s.account.uid === current.account.uid ? { ...s, profiles } : s,
        );
        localStorage.setItem(storage.sessions, JSON.stringify(next));
        return next;
      });
    },
    [current],
  );

  const setToken = useCallback(
    (token: string, sessionId?: string) => {
      if (!current) return;
      setSessions((prev) => {
        const next = prev.map((s) =>
          s.account.uid === current.account.uid
            ? { ...s, token, ...(sessionId ? { session_id: sessionId } : {}) }
            : s,
        );
        localStorage.setItem(storage.sessions, JSON.stringify(next));
        return next;
      });
    },
    [current],
  );

  const value: SessionContextValue = {
    ready,
    site,
    sessions,
    current,
    profileId,
    activeProfile,
    login,
    register,
    completeSetup,
    logout,
    switchAccount,
    selectProfile,
    refresh,
    setAccount,
    setProfiles,
    setToken,
    reloadSite,
  };

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionContextValue {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error("useSession must be used inside SessionProvider");
  return ctx;
}
