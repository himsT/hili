import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request } from "../lib/api";
import { ReportDialog } from "./ReportDialog";

const session = vi.hoisted(() => ({
  current: { token: "token", account: { uid: 1 } } as { token: string; account: { uid: number } } | null,
}));

vi.mock("../lib/session", () => ({
  useSession: () => ({
    current: session.current,
    profileId: "profile-1",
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

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

beforeEach(() => {
  session.current = { token: "token", account: { uid: 1 } };
  mockedRequest.mockReset();
});

afterEach(cleanup);

describe("ReportDialog", () => {
  it("submits once when the form is submitted twice", async () => {
    const pending = deferred<unknown>();
    let calls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/reports" && opts?.method === "POST") {
        calls += 1;
        return pending.promise;
      }
      return Promise.resolve({});
    });
    const onClose = vi.fn();
    render(
      <MemoryRouter>
        <ReportDialog targetType="video" targetId={7} onClose={onClose} />
      </MemoryRouter>,
    );
    const reason = screen.getByLabelText("举报原因");
    fireEvent.change(reason, { target: { value: "测试举报原因" } });
    const form = reason.closest("form") as HTMLFormElement;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(calls).toBe(1);
    expect(mockedRequest).toHaveBeenCalledWith(
      "/api/reports",
      expect.objectContaining({
        method: "POST",
        body: { target_type: "video", target_id: 7, reason: "测试举报原因" },
      }),
    );
    pending.resolve(undefined);
    expect(await screen.findByText("已提交，管理员会处理。")).toBeTruthy();
    const done = document.querySelector(".report-done") as HTMLElement;
    fireEvent.click(within(done).getByRole("button", { name: "关闭" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("asks guests to log in and preserves the current page", () => {
    session.current = null;
    const onClose = vi.fn();
    render(
      <MemoryRouter initialEntries={["/v/4?comment=2"]}>
        <ReportDialog targetType="video" targetId={4} onClose={onClose} />
      </MemoryRouter>,
    );
    expect(screen.getByText("登录后才能提交举报。")).toBeTruthy();
    expect(screen.queryByLabelText("举报原因")).toBeNull();
    const link = screen.getByRole("link", { name: "去登录" }) as HTMLAnchorElement;
    expect(link.getAttribute("href")).toBe("/login?next=%2Fv%2F4%3Fcomment%3D2");
    fireEvent.click(link);
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
