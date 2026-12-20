let playerPromise: Promise<typeof import("../components/Player")> | null = null;

export function loadPlayer(): Promise<typeof import("../components/Player")> {
  if (!playerPromise) playerPromise = import("../components/Player");
  return playerPromise;
}

function saveDataEnabled(): boolean {
  if (typeof navigator === "undefined") return false;
  const connection = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection;
  return connection?.saveData === true;
}

export function preloadVideoPlayer(): void {
  if (saveDataEnabled()) return;
  void loadPlayer().catch(() => {
    playerPromise = null;
  });
}

export function routePreloadKey(pathname: string): string | null {
  switch (pathname) {
    case "/":
      return null;
    case "/rank":
      return "rank";
    case "/publish":
      return "publish";
    case "/publish/post":
      return "publish-post";
    case "/messages":
      return "messages";
    case "/me":
      return "me";
    case "/settings":
      return "settings";
    case "/library":
      return "library";
    case "/history":
      return "history";
    case "/notifications":
      return "notifications";
    case "/about":
      return "about";
    case "/admin":
      return "admin";
    case "/admin/settings":
      return "admin-settings";
    case "/login":
      return "login";
    case "/register":
      return "register";
  }
  if (pathname.startsWith("/messages/")) return "messages";
  if (pathname.startsWith("/v/") && pathname.endsWith("/stats")) return "stats";
  if (pathname.startsWith("/v/")) return "watch";
  if (pathname.startsWith("/u/")) return "space";
  if (pathname.startsWith("/publish/post/")) return "publish-post";
  if (pathname.startsWith("/publish/video/")) return "edit-video";
  return null;
}

const routeLoaders: Record<string, () => Promise<unknown>> = {
  rank: () => import("../pages/Rank"),
  publish: () => import("../pages/Publish"),
  "publish-post": () => import("../pages/PublishPost"),
  "edit-video": () => import("../pages/EditVideo"),
  messages: () => import("../pages/Messages"),
  me: () => import("../pages/Me"),
  settings: () => import("../pages/Settings"),
  library: () => import("../pages/Library"),
  history: () => import("../pages/History"),
  notifications: () => import("../pages/Notifications"),
  about: () => import("../pages/About"),
  admin: () => import("../pages/Admin"),
  "admin-settings": () => import("../pages/AdminSettings"),
  login: () => import("../pages/Login"),
  register: () => import("../pages/Register"),
  stats: () => import("../pages/Stats"),
  watch: () => import("../pages/Watch"),
  space: () => import("../pages/Space"),
};

const started = new Set<string>();

export function preloadRoute(pathname: string): void {
  if (saveDataEnabled()) return;
  const key = routePreloadKey(pathname);
  if (!key || started.has(key)) return;
  const loader = routeLoaders[key];
  if (!loader) return;
  started.add(key);
  void loader().catch(() => started.delete(key));
}
