import { Suspense, useEffect, useRef, useState, type ReactNode } from "react";
import { useLocation, useNavigate, useNavigationType, Link } from "react-router-dom";
import {
  Bell,
  ChevronDown,
  History as HistoryIcon,
  Home,
  Info,
  Keyboard,
  Layers,
  LogOut,
  Mail,
  Plus,
  Search,
  Settings as SettingsIcon,
  Star,
  TrendingUp,
  UserRound,
  X,
} from "lucide-react";
import { request, type Suggestion } from "../lib/api";
import { useSession } from "../lib/session";
import { Avatar } from "./ui";
import { ShortcutHelp } from "./ShortcutHelp";
import { UNREAD_REFRESH_EVENT } from "../lib/unread";
import { preloadRoute } from "../lib/preload";
import { PageLoading } from "./Feedback";
import { BackToTop } from "./BackToTop";

export function BrandMark({ name }: { name: string }) {
  return <span className="brand-mark">{[...name][0] ?? "H"}</span>;
}

export function Shell({ children }: { children: ReactNode }) {
  const { site, current, sessions, profileId, selectProfile, switchAccount, logout } = useSession();
  const location = useLocation();
  const navigationType = useNavigationType();
  const navigate = useNavigate();
  const [menuOpen, setMenuOpen] = useState(false);
  const [unread, setUnread] = useState(0);
  const [messageUnread, setMessageUnread] = useState(0);
  const [mobileSearchOpen, setMobileSearchOpen] = useState(false);
  const [query, setQuery] = useState(new URLSearchParams(location.search).get("q") ?? "");
  const menuRef = useRef<HTMLDivElement>(null);
  const accountBtnRef = useRef<HTMLButtonElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const searchWrapRef = useRef<HTMLDivElement>(null);
  const mobileSearchBtnRef = useRef<HTMLButtonElement>(null);
  const [recent, setRecent] = useState<string[]>(() => {
    try {
      const raw = localStorage.getItem("hili.recent_searches.v1");
      const parsed = raw ? JSON.parse(raw) : [];
      return Array.isArray(parsed) ? parsed.filter((v) => typeof v === "string").slice(0, 8) : [];
    } catch {
      return [];
    }
  });
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchIndex, setSearchIndex] = useState(-1);
  const [suggestions, setSuggestions] = useState<Suggestion[]>([]);
  const [helpOpen, setHelpOpen] = useState(false);
  const badgesLoaded = useRef(false);
  const name = site?.site_name ?? "";
  const scrollPositions = useRef<Record<string, number>>({});
  const activeKeyRef = useRef(location.key);
  const restoringRef = useRef(false);
  activeKeyRef.current = location.key;

  useEffect(() => {
    try {
      const raw = sessionStorage.getItem("hili.scroll.v1");
      if (raw) scrollPositions.current = JSON.parse(raw) ?? {};
    } catch {
      scrollPositions.current = {};
    }
    const saveScroll = () => {
      if (activeKeyRef.current !== location.key || restoringRef.current) return;
      scrollPositions.current[location.key] = window.scrollY;
      try {
        sessionStorage.setItem("hili.scroll.v1", JSON.stringify(scrollPositions.current));
      } catch {
        // private mode may block storage
      }
    };
    window.addEventListener("scroll", saveScroll, { passive: true });
    return () => {
      saveScroll();
      window.removeEventListener("scroll", saveScroll);
    };
  }, [location.key]);

  useEffect(() => {
    if (location.hash) return;
    if (navigationType !== "POP") {
      const frame = window.requestAnimationFrame(() => window.scrollTo(0, 0));
      return () => window.cancelAnimationFrame(frame);
    }
    const saved = scrollPositions.current[location.key] ?? 0;
    if (saved <= 0) {
      const frame = window.requestAnimationFrame(() => window.scrollTo(0, 0));
      return () => window.cancelAnimationFrame(frame);
    }
    let cancelled = false;
    let attempts = 0;
    let timer = 0;
    restoringRef.current = true;
    const restore = () => {
      if (cancelled) return;
      window.scrollTo(0, saved);
      attempts += 1;
      if (Math.abs(window.scrollY - saved) > 2 && attempts < 12) {
        timer = window.setTimeout(restore, 60);
      } else {
        restoringRef.current = false;
      }
    };
    const frame = window.requestAnimationFrame(restore);
    return () => {
      cancelled = true;
      restoringRef.current = false;
      window.cancelAnimationFrame(frame);
      window.clearTimeout(timer);
    };
  }, [location.key, location.hash, navigationType]);

  useEffect(() => {
    setQuery(new URLSearchParams(location.search).get("q") ?? "");
  }, [location.search]);

  useEffect(() => {
    setSearchIndex(-1);
  }, [query, searchOpen, mobileSearchOpen, suggestions, recent]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        searchRef.current?.focus();
        return;
      }
      const target = e.target as HTMLElement | null;
      const typing =
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable);
      if (!typing && e.key === "?") {
        e.preventDefault();
        setHelpOpen(true);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    if (!searchOpen) return;
    const onDown = (e: MouseEvent) => {
      if (searchWrapRef.current && !searchWrapRef.current.contains(e.target as Node)) {
        setSearchOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSearchOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [searchOpen]);

  useEffect(() => {
    const q = query.trim();
    if ((!searchOpen && !mobileSearchOpen) || !q) {
      setSuggestions([]);
      return;
    }
    let alive = true;
    const timer = window.setTimeout(() => {
      request<{ items: Suggestion[] }>(
        `/api/search/suggest?q=${encodeURIComponent(q)}`,
        current ? { token: current.token, profileId } : {},
      )
        .then((data) => {
          if (alive) setSuggestions(data.items ?? []);
        })
        .catch(() => {
          if (alive) setSuggestions([]);
        });
    }, 180);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [query, searchOpen, mobileSearchOpen, current, profileId]);

  function rememberSearch(value: string) {
    const next = [value, ...recent.filter((item) => item !== value)].slice(0, 8);
    setRecent(next);
    try {
      localStorage.setItem("hili.recent_searches.v1", JSON.stringify(next));
    } catch {
      // private mode may block storage
    }
  }

  function clearRecent() {
    setRecent([]);
    try {
      localStorage.removeItem("hili.recent_searches.v1");
    } catch {
      // ignore
    }
  }

  function chooseSearch(value: string) {
    const q = value.trim();
    if (!q) return;
    rememberSearch(q);
    navigate(`/?q=${encodeURIComponent(q)}`);
    setSearchOpen(false);
    setMobileSearchOpen(false);
    setSearchIndex(-1);
  }

  function closeMobileSearch() {
    setMobileSearchOpen(false);
    setSearchIndex(-1);
    window.requestAnimationFrame(() => mobileSearchBtnRef.current?.focus());
  }

  useEffect(() => {
    if (!menuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) setMenuOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setMenuOpen(false);
        accountBtnRef.current?.focus();
        return;
      }
      if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) return;
      const items = Array.from(
        menuRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [],
      ).filter((el) => el.getClientRects().length > 0);
      if (items.length === 0) return;
      const current = items.indexOf(document.activeElement as HTMLElement);
      let next = current;
      if (e.key === "ArrowDown") next = current < 0 ? 0 : (current + 1) % items.length;
      else if (e.key === "ArrowUp") next = current < 0 ? items.length - 1 : (current - 1 + items.length) % items.length;
      else if (e.key === "Home") next = 0;
      else if (e.key === "End") next = items.length - 1;
      e.preventDefault();
      items[next].focus();
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [menuOpen]);

  useEffect(() => {
    if (!current) {
      badgesLoaded.current = false;
      setUnread(0);
      setMessageUnread(0);
      return;
    }
    let alive = true;
    let idleId: number | null = null;
    let initialTimer = 0;
    const loadUnread = () => {
      request<{ notifications: number; messages: number }>("/api/me/badges", {
        token: current.token,
        profileId,
      })
        .then((data) => {
          if (!alive) return;
          setUnread(data.notifications ?? 0);
          setMessageUnread(data.messages ?? 0);
        })
        .catch(() => undefined);
    };
    const w = window as Window & {
      requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => number;
      cancelIdleCallback?: (id: number) => void;
    };
    if (!badgesLoaded.current) {
      // The badges are not needed to paint the page; wait for idle so they do
      // not compete with the first feed/player request on the critical path.
      badgesLoaded.current = true;
      if (w.requestIdleCallback) {
        idleId = w.requestIdleCallback(loadUnread, { timeout: 650 });
      } else {
        initialTimer = window.setTimeout(loadUnread, 250);
      }
    } else {
      loadUnread();
    }
    const onVisible = () => {
      if (document.visibilityState === "visible") loadUnread();
    };
    const onRefresh = () => loadUnread();
    window.addEventListener("focus", onVisible);
    window.addEventListener(UNREAD_REFRESH_EVENT, onRefresh);
    document.addEventListener("visibilitychange", onVisible);
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") loadUnread();
    }, 60000);
    return () => {
      alive = false;
      if (idleId != null) w.cancelIdleCallback?.(idleId);
      if (initialTimer) window.clearTimeout(initialTimer);
      window.clearInterval(timer);
      window.removeEventListener("focus", onVisible);
      window.removeEventListener(UNREAD_REFRESH_EVENT, onRefresh);
      document.removeEventListener("visibilitychange", onVisible);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current, profileId, location.pathname]);

  const searchItems = query.trim()
    ? suggestions.map((item) => item.title)
    : recent;
  const activeSearchItem = searchIndex >= 0 ? searchItems[searchIndex] : undefined;

  const nav = [
    { to: "/", label: "首页", icon: Home },
    { to: "/rank", label: "排行", icon: TrendingUp },
    { to: "/publish", label: "投稿", icon: Plus },
    { to: "/messages", label: "私信", icon: Mail, badge: messageUnread },
    { to: "/me", label: "我的", icon: UserRound },
  ];
  const preloadLink = (to: string) => ({
    onMouseEnter: () => preloadRoute(to),
    onFocus: () => preloadRoute(to),
    onTouchStart: () => preloadRoute(to),
  });
  const meActive =
    location.pathname.startsWith("/me") ||
    location.pathname.startsWith("/settings") ||
    location.pathname.startsWith("/history") ||
    location.pathname.startsWith("/library") ||
    location.pathname.startsWith("/notifications");

  return (
    <div className="app">
      <a href="#main-content" className="skip-link">
        跳到主要内容
      </a>
      <aside className="rail">
        <Link to="/" className="rail-brand" aria-label={name || "首页"}>
          <BrandMark name={name} />
          {name && <span className="rail-brand-name">{name}</span>}
        </Link>
        <nav className="rail-nav" aria-label="主导航">
          {nav.map(({ to, label, icon: Icon, badge }) => {
            const active =
              to === "/"
                ? location.pathname === "/"
                : to === "/me"
                  ? meActive
                  : location.pathname.startsWith(to);
            return (
              <Link
                key={to}
                to={to}
                className="rail-link"
                data-active={active}
                aria-current={active ? "page" : undefined}
                {...preloadLink(to)}
              >
                <span className="rail-icon">
                  <Icon size={19} strokeWidth={1.5} />
                  {badge ? <span className="nav-badge">{badge > 99 ? "99+" : badge}</span> : null}
                </span>
                <span>{label}</span>
              </Link>
            );
          })}
        </nav>
        <div className="rail-spacer" />
        <Link to="/settings" className="rail-avatar" aria-label="账号设置" {...preloadLink("/settings")}>
          {current ? <Avatar name={current.account.username} size={32} /> : <UserRound size={16} />}
        </Link>
      </aside>

      <div className="main">
        <header className="topbar">
          <Link to="/" className="topbar-brand">
            {name}
          </Link>
          <div className="search-wrap" ref={searchWrapRef}>
            <form
              className="search"
              onSubmit={(e) => {
                e.preventDefault();
                if (activeSearchItem) {
                  chooseSearch(activeSearchItem);
                  return;
                }
                const q = query.trim();
                if (q) rememberSearch(q);
                navigate(q ? `/?q=${encodeURIComponent(q)}` : "/");
                setSearchOpen(false);
              }}
              role="search"
            >
              <Search size={15} strokeWidth={1.6} />
              <input
                ref={searchRef}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onFocus={() => {
                  setSearchOpen(true);
                  setMobileSearchOpen(false);
                }}
                onKeyDown={(e) => {
                  if (!searchOpen) return;
                  if (e.key === "ArrowDown" && searchItems.length > 0) {
                    e.preventDefault();
                    setSearchIndex((prev) => (prev + 1) % searchItems.length);
                  } else if (e.key === "ArrowUp" && searchItems.length > 0) {
                    e.preventDefault();
                    setSearchIndex((prev) => (prev <= 0 ? searchItems.length - 1 : prev - 1));
                  } else if (e.key === "Escape") {
                    setSearchOpen(false);
                    setSearchIndex(-1);
                  } else if (e.key === "Enter" && activeSearchItem) {
                    e.preventDefault();
                    chooseSearch(activeSearchItem);
                  }
                }}
                placeholder="搜索视频、作者"
                aria-label="搜索"
                enterKeyHint="search"
                role="combobox"
                aria-autocomplete="list"
                aria-expanded={searchOpen && searchItems.length > 0}
                aria-controls="search-suggestions"
                aria-activedescendant={
                  searchIndex >= 0 && activeSearchItem ? `search-option-${searchIndex}` : undefined
                }
              />
              <kbd>⌘K</kbd>
            </form>
            {searchOpen && query.trim() && suggestions.length > 0 && (
              <div className="search-recent">
                <div id="search-suggestions" role="listbox" aria-label="搜索建议">
                  {suggestions.map((item, index) => (
                    <button
                      key={item.id}
                      id={`search-option-${index}`}
                      type="button"
                      role="option"
                      aria-selected={searchIndex === index}
                      data-active={searchIndex === index}
                      className="search-recent-item"
                      onMouseEnter={() => setSearchIndex(index)}
                      onClick={() => chooseSearch(item.title)}
                    >
                      <Search size={12} strokeWidth={1.7} />
                      <span className="suggestion-title">{item.title}</span>
                    </button>
                  ))}
                </div>
              </div>
            )}
            {searchOpen && !query.trim() && recent.length > 0 && (
              <div className="search-recent">
                <div className="search-recent-head">
                  <span>最近搜索</span>
                  <button type="button" onClick={clearRecent}>
                    清除
                  </button>
                </div>
                <div id="search-suggestions" role="listbox" aria-label="最近搜索">
                  {recent.map((item, index) => (
                    <button
                      key={item}
                      id={`search-option-${index}`}
                      type="button"
                      role="option"
                      aria-selected={searchIndex === index}
                      data-active={searchIndex === index}
                      className="search-recent-item"
                      onMouseEnter={() => setSearchIndex(index)}
                      onClick={() => chooseSearch(item)}
                    >
                      <Search size={12} strokeWidth={1.7} />
                      {item}
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>
          <div className="topbar-actions">
            <button
              ref={mobileSearchBtnRef}
              className="icon-btn mobile-search-btn"
              onClick={() => {
                setMobileSearchOpen((v) => !v);
                setSearchOpen(false);
                setSearchIndex(-1);
              }}
              aria-label="搜索"
              aria-expanded={mobileSearchOpen}
              aria-controls="mobile-search-bar"
            >
              <Search size={18} strokeWidth={1.7} />
            </button>
            {current && (
              <button
                className="icon-btn bell-btn"
                onClick={() => navigate("/notifications")}
                onMouseEnter={() => preloadRoute("/notifications")}
                onFocus={() => preloadRoute("/notifications")}
                aria-label="通知"
              >
                <Bell size={18} strokeWidth={1.7} />
                {unread > 0 && <span className="bell-dot">{unread > 99 ? "99+" : unread}</span>}
              </button>
            )}
            <Link to="/publish" className="btn btn-primary topbar-publish" {...preloadLink("/publish")}>
              <Plus size={15} strokeWidth={1.8} />
              投稿
            </Link>
            <div style={{ position: "relative" }} ref={menuRef}>
              <button
                ref={accountBtnRef}
                className="account-btn"
                onClick={() => (current ? setMenuOpen((v) => !v) : navigate("/login"))}
                aria-expanded={current ? menuOpen : undefined}
                aria-haspopup={current ? "menu" : undefined}
              >
                {current && <Avatar name={current.account.username} size={26} />}
                <span>{current?.account.username ?? "未登录"}</span>
                <ChevronDown size={14} strokeWidth={1.6} />
              </button>
              {menuOpen && current && (
                <div className="account-menu" role="menu">
                  <div className="account-menu-head">
                    <span className="kicker">当前账号</span>
                    <strong>{current.account.username}</strong>
                    <span className="num">UID {current.account.uid}</span>
                  </div>
                  {current.profiles.length > 0 && (
                    <div className="account-menu-group">
                      <span className="kicker">推荐画像</span>
                      {current.profiles.map((profile) => (
                        <button
                          key={profile.id}
                          role="menuitem"
                          className="account-menu-item"
                          data-current={profile.id === profileId}
                          onClick={() => {
                            selectProfile(profile.id);
                            setMenuOpen(false);
                          }}
                        >
                          <Layers size={15} strokeWidth={1.7} />
                          <span>{profile.name}</span>
                          {profile.id === profileId ? (
                            <span className="num uid">当前</span>
                          ) : profile.is_default ? (
                            <span className="num uid">默认</span>
                          ) : null}
                        </button>
                      ))}
                    </div>
                  )}
                  {sessions.length > 1 && (
                    <div className="account-menu-group">
                      <span className="kicker">切换账号</span>
                      {sessions.map((s) => (
                        <button
                          key={s.account.uid}
                          role="menuitem"
                          className="account-menu-item"
                          data-current={s.account.uid === current.account.uid}
                          onClick={() => {
                            switchAccount(s.account.uid);
                            setMenuOpen(false);
                          }}
                        >
                          <Avatar name={s.account.username} size={22} />
                          <span>{s.account.username}</span>
                          <span className="num uid">{s.account.uid}</span>
                        </button>
                      ))}
                    </div>
                  )}
                  <div className="account-menu-group">
                    <Link
                      to="/login?add=1"
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                    >
                      <Plus size={15} strokeWidth={1.7} />
                      <span>登录另一个账号</span>
                    </Link>
                    <Link
                      to={`/u/${current.account.uid}`}
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                    >
                      <UserRound size={15} strokeWidth={1.7} />
                      <span>我的空间</span>
                    </Link>
                    <Link
                      to="/messages"
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                    >
                      <Mail size={15} strokeWidth={1.7} />
                      <span>私信</span>
                    </Link>
                    <Link
                      to="/history"
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                      {...preloadLink("/history")}
                    >
                      <HistoryIcon size={15} strokeWidth={1.7} />
                      <span>观看历史</span>
                    </Link>
                    <Link
                      to="/library"
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                      {...preloadLink("/library")}
                    >
                      <Star size={15} strokeWidth={1.7} />
                      <span>我的收藏</span>
                    </Link>
                    <Link
                      to="/about"
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                      {...preloadLink("/about")}
                    >
                      <Info size={15} strokeWidth={1.7} />
                      <span>关于本站</span>
                    </Link>
                    <button
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => {
                        setHelpOpen(true);
                        setMenuOpen(false);
                      }}
                    >
                      <Keyboard size={15} strokeWidth={1.7} />
                      <span>快捷键</span>
                    </button>
                    <Link
                      to="/settings"
                      role="menuitem"
                      className="account-menu-item"
                      onClick={() => setMenuOpen(false)}
                      {...preloadLink("/settings")}
                    >
                      <SettingsIcon size={15} strokeWidth={1.7} />
                      <span>账号设置</span>
                    </Link>
                    <button
                      role="menuitem"
                      className="account-menu-item danger"
                      onClick={() => {
                        logout();
                        setMenuOpen(false);
                        navigate("/login");
                      }}
                    >
                      <LogOut size={15} strokeWidth={1.7} />
                      <span>退出当前账号</span>
                    </button>
                  </div>
                </div>
              )}
            </div>
          </div>
        </header>
        {helpOpen && <ShortcutHelp onClose={() => setHelpOpen(false)} />}
        {mobileSearchOpen && (
          <div className="mobile-search-wrap">
            <form
              id="mobile-search-bar"
              className="mobile-search-bar"
              onSubmit={(e) => {
                e.preventDefault();
                if (activeSearchItem) {
                  chooseSearch(activeSearchItem);
                  return;
                }
                const q = query.trim();
                if (q) rememberSearch(q);
                navigate(q ? `/?q=${encodeURIComponent(q)}` : "/");
                setMobileSearchOpen(false);
                setSearchIndex(-1);
              }}
            >
              <Search size={16} strokeWidth={1.7} />
              <input
                autoFocus
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "ArrowDown" && searchItems.length > 0) {
                    e.preventDefault();
                    setSearchIndex((prev) => (prev + 1) % searchItems.length);
                  } else if (e.key === "ArrowUp" && searchItems.length > 0) {
                    e.preventDefault();
                    setSearchIndex((prev) => (prev <= 0 ? searchItems.length - 1 : prev - 1));
                  } else if (e.key === "Escape") {
                    closeMobileSearch();
                  } else if (e.key === "Enter" && activeSearchItem) {
                    e.preventDefault();
                    chooseSearch(activeSearchItem);
                  }
                }}
                placeholder="搜索视频、作者"
                aria-label="搜索"
                enterKeyHint="search"
                role="combobox"
                aria-autocomplete="list"
                aria-expanded={searchItems.length > 0}
                aria-controls="mobile-search-suggestions"
                aria-activedescendant={
                  searchIndex >= 0 && activeSearchItem ? `mobile-search-option-${searchIndex}` : undefined
                }
              />
              <button type="button" className="icon-btn" onClick={closeMobileSearch} aria-label="关闭搜索">
                <X size={16} strokeWidth={1.7} />
              </button>
            </form>
            {searchItems.length > 0 && (
              <div className="search-recent mobile-search-recent">
                {!query.trim() && (
                  <div className="search-recent-head">
                    <span>最近搜索</span>
                    <button type="button" onClick={clearRecent}>
                      清除
                    </button>
                  </div>
                )}
                <div
                  id="mobile-search-suggestions"
                  role="listbox"
                  aria-label={query.trim() ? "搜索建议" : "最近搜索"}
                >
                  {searchItems.map((item, index) => (
                    <button
                      key={`${item}-${index}`}
                      id={`mobile-search-option-${index}`}
                      type="button"
                      role="option"
                      aria-selected={searchIndex === index}
                      data-active={searchIndex === index}
                      className="search-recent-item"
                      onMouseEnter={() => setSearchIndex(index)}
                      onClick={() => chooseSearch(item)}
                    >
                      <Search size={12} strokeWidth={1.7} />
                      <span className={query.trim() ? "suggestion-title" : undefined}>{item}</span>
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>
        )}
        {current && site?.email_verification_enabled && !current.account.email_verified_at && (
          <div className="verify-banner" role="status">
            <span>
              {current.account.email
                ? "邮箱还没验证，发布、评论和互动会被限制。"
                : "还没绑定邮箱，发布、评论和互动会被限制。"}
            </span>
            <Link to="/settings">{current.account.email ? "重发验证邮件" : "去绑定邮箱"}</Link>
          </div>
        )}
        <main className="content" id="main-content" tabIndex={-1}>
          <Suspense fallback={<PageLoading />}>
            <div className="page-stage" key={location.pathname}>
              {children}
            </div>
          </Suspense>
        </main>
        <BackToTop />
      </div>
    </div>
  );
}
