import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request } from "../lib/api";
import { ReportDialog } from "./ReportDialog";

vi.mock("../lib/session", () => ({
  useSession: () => ({
    current: { token: "token", account: { uid: 1 } },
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
      <ReportDialog targetType="video" targetId={7} onClose={onClose} />,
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
});
