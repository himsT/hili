import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
import AdminSettings from "./AdminSettings";

const session = vi.hoisted(() => ({
  current: { token: "admin-token", account: { uid: 1, is_admin: true } },
}));

vi.mock("../lib/session", () => ({
  useSession: () => ({
    current: session.current,
    profileId: "profile-1",
    site: null,
    reloadSite: vi.fn(),
  }),
}));

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    request: vi.fn(),
  };
});

const mockedRequest = vi.mocked(request);

const settingsPayload = {
  settings: [
    { key: "site_name", value: "hili" },
    { key: "registration_open", value: true },
    { key: "email_verification_enabled", value: false },
    { key: "personalized_feed_enabled", value: true },
    { key: "parsing_enabled", value: true },
    { key: "audit_log_retention_days", value: 90 },
    { key: "ytdlp_concurrency", value: 2 },
    { key: "ip_rate_limit", value: 60 },
    { key: "heat_half_life_days", value: 7 },
    { key: "server_port", value: 8080 },
    {
      key: "heat_weights",
      value: { like: 3, comment: 5, favorite: 4, coin: 3, share: 2, view: 0.1 },
    },
    { key: "default_profile_template", value: { custom_css: "" } },
  ],
  effective_port: 8080,
};

const statsPayload = {
  accounts: 12,
  profiles: 14,
  videos: 8,
  comments: 21,
  blocked_streams: 2,
  blocked_events: 3,
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/admin/settings"]}>
      <AdminSettings />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation((path: string) => {
    if (path === "/api/admin/settings") return Promise.resolve(settingsPayload);
    if (path === "/api/admin/stats") return Promise.resolve(statsPayload);
    return Promise.resolve({});
  });
});

afterEach(cleanup);

describe("AdminSettings page", () => {
  it("shows a loading skeleton before the settings form is ready", async () => {
    const pending = deferred<typeof settingsPayload>();
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/admin/settings") return pending.promise;
      if (path === "/api/admin/stats") return Promise.resolve(statsPayload);
      return Promise.resolve({});
    });

    renderPage();
    expect(screen.getByRole("status", { name: "正在读取全站配置" })).toBeTruthy();
    expect(screen.queryByLabelText("站点名称")).toBeNull();

    pending.resolve(settingsPayload);
    const siteName = (await screen.findByLabelText("站点名称")) as HTMLInputElement;
    expect(siteName.value).toBe("hili");
    expect(screen.queryByRole("status", { name: "正在读取全站配置" })).toBeNull();
  });

  it("replaces the form with a retryable error when loading fails", async () => {
    let loads = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/admin/settings") {
        loads += 1;
        if (loads === 1) return Promise.reject(new ApiError(503, "unavailable", "后台暂不可用"));
        return Promise.resolve(settingsPayload);
      }
      if (path === "/api/admin/stats") return Promise.resolve(statsPayload);
      return Promise.resolve({});
    });

    renderPage();
    expect(await screen.findByText("没能读取全站配置")).toBeTruthy();
    expect(screen.getByText("后台暂不可用")).toBeTruthy();
    expect(screen.queryByLabelText("站点名称")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    const siteName = (await screen.findByLabelText("站点名称")) as HTMLInputElement;
    expect(siteName.value).toBe("hili");
    expect(loads).toBe(2);
  });

  it("marks invalid JSON in place and blocks saving until it is fixed", async () => {
    renderPage();
    const template = (await screen.findByLabelText("默认主页模板")) as HTMLTextAreaElement;
    fireEvent.change(template, { target: { value: "{broken" } });
    fireEvent.click(screen.getByRole("button", { name: /保存改动/ }));

    expect(await screen.findByText("默认主页模板不是合法 JSON")).toBeTruthy();
    expect(template.getAttribute("aria-invalid")).toBe("true");
    expect(document.querySelector('.setting-row[data-invalid="true"]')).toBeTruthy();
    expect(
      mockedRequest.mock.calls.some(
        ([path, opts]) => path === "/api/admin/settings" && opts?.method === "PATCH",
      ),
    ).toBe(false);
  });

  it("saves the parsing switch", async () => {
    let patchBody: unknown = null;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/admin/settings" && opts?.method === "PATCH") {
        patchBody = opts.body;
        return Promise.resolve({});
      }
      if (path === "/api/admin/settings") return Promise.resolve(settingsPayload);
      if (path === "/api/admin/stats") return Promise.resolve(statsPayload);
      return Promise.resolve({});
    });
    renderPage();
    const toggle = (await screen.findByRole("switch", { name: "源解析" })) as HTMLButtonElement;
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(screen.getByRole("button", { name: /保存改动/ }));
    await waitFor(() => expect(patchBody).toEqual({ parsing_enabled: false }));
  });

  it("keeps edits and reports failures when saving fails", async () => {
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path === "/api/admin/settings" && opts?.method === "PATCH") {
        return Promise.reject(new ApiError(503, "unavailable", "保存服务暂不可用"));
      }
      if (path === "/api/admin/settings") return Promise.resolve(settingsPayload);
      if (path === "/api/admin/stats") return Promise.resolve(statsPayload);
      return Promise.resolve({});
    });

    renderPage();
    const siteName = (await screen.findByLabelText("站点名称")) as HTMLInputElement;
    fireEvent.change(siteName, { target: { value: "新站点" } });
    fireEvent.click(screen.getByRole("button", { name: /保存改动/ }));

    await waitFor(() =>
      expect(document.querySelector(".admin-savebar-error")?.textContent).toContain(
        "保存服务暂不可用",
      ),
    );
    expect(document.querySelector('.toast[data-kind="error"]')?.textContent).toContain(
      "保存服务暂不可用",
    );
    expect(siteName.value).toBe("新站点");
    expect((screen.getByRole("button", { name: /保存改动/ }) as HTMLButtonElement).disabled).toBe(
      false,
    );
  });
});
