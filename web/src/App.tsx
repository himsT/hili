import { lazy, Suspense } from "react";
import { Navigate, Route, Routes, useLocation } from "react-router-dom";
import { useSession } from "./lib/session";
import { Shell } from "./components/Shell";
import Home from "./pages/Home";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { safeNextPath } from "./lib/next";
import { isPublicPath } from "./lib/routes";

const Setup = lazy(() => import("./pages/Setup"));
const Login = lazy(() => import("./pages/Login"));
const Register = lazy(() => import("./pages/Register"));
const ForgotPassword = lazy(() => import("./pages/ForgotPassword"));
const ResetPassword = lazy(() => import("./pages/ResetPassword"));
const VerifyEmail = lazy(() => import("./pages/VerifyEmail"));
const Settings = lazy(() => import("./pages/Settings"));
const AdminSettings = lazy(() => import("./pages/AdminSettings"));
const Admin = lazy(() => import("./pages/Admin"));
const Rank = lazy(() => import("./pages/Rank"));
const Stats = lazy(() => import("./pages/Stats"));
const Notifications = lazy(() => import("./pages/Notifications"));
const Library = lazy(() => import("./pages/Library"));
const History = lazy(() => import("./pages/History"));
const Messages = lazy(() => import("./pages/Messages"));
const Me = lazy(() => import("./pages/Me"));
const Publish = lazy(() => import("./pages/Publish"));
const PublishPost = lazy(() => import("./pages/PublishPost"));
const EditVideo = lazy(() => import("./pages/EditVideo"));
const Watch = lazy(() => import("./pages/Watch"));
const Space = lazy(() => import("./pages/Space"));
const About = lazy(() => import("./pages/About"));

function Boot() {
  return (
    <div className="boot-shell" role="status" aria-label="正在载入">
      <aside className="boot-rail" aria-hidden="true">
        <div className="boot-brand">
          <i />
          <b />
        </div>
        <span className="boot-nav-item" data-active="true" />
        <span className="boot-nav-item" />
        <span className="boot-nav-item" />
        <span className="boot-nav-item" />
        <span className="boot-nav-item" />
      </aside>
      <div className="boot-main" aria-hidden="true">
        <div className="boot-top">
          <span className="boot-search" />
          <span className="boot-pill" />
          <span className="boot-avatar" />
        </div>
        <div className="boot-content">
          <div className="boot-head">
            <span />
            <span />
            <span />
            <em className="boot-status">正在载入</em>
          </div>
          <div className="boot-cards">
            <span />
            <span />
            <span />
            <span />
          </div>
        </div>
      </div>
    </div>
  );
}

export default function App() {
  const { ready, site, current } = useSession();
  const location = useLocation();

  if (!ready) return <Boot />;

  if (site?.setup_required) {
    return (
      <ErrorBoundary>
        <Suspense fallback={<Boot />}>
          <Routes>
                <Route path="/setup" element={<Setup />} />
                <Route path="*" element={<Navigate to="/setup" replace />} />
          </Routes>
        </Suspense>
      </ErrorBoundary>
    );
  }

  const isPublic = isPublicPath(location.pathname);
  const addingAccount = new URLSearchParams(location.search).get("add") === "1";

  if (!current && !isPublic) {
    const nextPath = `${location.pathname}${location.search}${location.hash}`;
    return (
      <Navigate
        to={`/login${location.pathname === "/" && !location.search && !location.hash ? "" : `?next=${encodeURIComponent(nextPath)}`}`}
        replace
      />
    );
  }

  if (current && (location.pathname === "/login" || location.pathname === "/register") && !addingAccount) {
    const next = safeNextPath(new URLSearchParams(location.search).get("next"));
    return <Navigate to={next} replace />;
  }

  return (
    <ErrorBoundary>
      <Suspense fallback={<Boot />}>
        <Routes>
      <Route path="/setup" element={<Setup />} />
      <Route path="/login" element={<Login />} />
      <Route path="/register" element={<Register />} />
      <Route path="/forgot-password" element={<ForgotPassword />} />
      <Route path="/reset-password" element={<ResetPassword />} />
      <Route path="/verify-email" element={<VerifyEmail />} />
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
        path="/publish/post/:id"
        element={
          <Shell>
            <PublishPost />
          </Shell>
        }
      />
      <Route
        path="/publish/video/:id"
        element={
          <Shell>
            <EditVideo />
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
        path="/about"
        element={
          <Shell>
            <About />
          </Shell>
        }
      />
      <Route
        path="/me"
        element={
          <Shell>
            <Me />
          </Shell>
        }
      />
      <Route
        path="/messages"
        element={
          <Shell>
            <Messages />
          </Shell>
        }
      />
      <Route
        path="/messages/:uid"
        element={
          <Shell>
            <Messages />
          </Shell>
        }
      />
      <Route
        path="/history"
        element={
          <Shell>
            <History />
          </Shell>
        }
      />
      <Route
        path="/library"
        element={
          <Shell>
            <Library />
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
      </Suspense>
    </ErrorBoundary>
  );
}
