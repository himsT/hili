import { Navigate, Route, Routes, useLocation } from "react-router-dom";
import { useSession } from "./lib/session";
import { Shell } from "./components/Shell";
import Setup from "./pages/Setup";
import Login from "./pages/Login";
import Register from "./pages/Register";
import Home from "./pages/Home";
import Settings from "./pages/Settings";
import AdminSettings from "./pages/AdminSettings";
import Admin from "./pages/Admin";
import Rank from "./pages/Rank";
import Stats from "./pages/Stats";
import Notifications from "./pages/Notifications";
import Publish from "./pages/Publish";
import PublishPost from "./pages/PublishPost";
import Watch from "./pages/Watch";
import Space from "./pages/Space";

function Boot() {
  return (
    <div className="boot">
      <span className="boot-mark">···</span>
    </div>
  );
}

export default function App() {
  const { ready, site, current } = useSession();
  const location = useLocation();

  if (!ready) return <Boot />;

  if (site?.setup_required) {
    return (
      <Routes>
        <Route path="/setup" element={<Setup />} />
        <Route path="*" element={<Navigate to="/setup" replace />} />
      </Routes>
    );
  }

  const authPaths = ["/login", "/register"];
  const isAuthPage = authPaths.includes(location.pathname);
  const isWatch = location.pathname.startsWith("/v/");
  const isSpace = location.pathname.startsWith("/u/");
  const isRank = location.pathname.startsWith("/rank");
  const isPublic = isAuthPage || isWatch || isSpace || isRank;
  const addingAccount = new URLSearchParams(location.search).get("add") === "1";

  if (!current && !isPublic) {
    return <Navigate to={`/login${location.pathname === "/" ? "" : `?next=${encodeURIComponent(location.pathname)}`}`} replace />;
  }

  if (current && isAuthPage && !addingAccount) {
    return <Navigate to="/" replace />;
  }

  return (
    <Routes>
      <Route path="/setup" element={<Setup />} />
      <Route path="/login" element={<Login />} />
      <Route path="/register" element={<Register />} />
      <Route
        path="/"
        element={
          <Shell>
            <Home />
          </Shell>
        }
      />
      <Route
        path="/rank"
        element={
          <Shell>
            <Rank />
          </Shell>
        }
      />
      <Route
        path="/publish"
        element={
          <Shell>
            <Publish />
          </Shell>
        }
      />
      <Route
        path="/publish/post"
        element={
          <Shell>
            <PublishPost />
          </Shell>
        }
      />
      <Route
        path="/v/:id/stats"
        element={
          <Shell>
            <Stats />
          </Shell>
        }
      />
      <Route
        path="/v/:id"
        element={
          <Shell>
            <Watch />
          </Shell>
        }
      />
      <Route
        path="/u/:uid"
        element={
          <Shell>
            <Space />
          </Shell>
        }
      />
      <Route
        path="/notifications"
        element={
          <Shell>
            <Notifications />
          </Shell>
        }
      />
      <Route
        path="/settings"
        element={
          <Shell>
            <Settings />
          </Shell>
        }
      />
      <Route
        path="/admin"
        element={
          <Shell>
            <Admin />
          </Shell>
        }
      />
      <Route
        path="/admin/settings"
        element={
          <Shell>
            <AdminSettings />
          </Shell>
        }
      />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
