import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
import Messages from "./Messages";

vi.mock("../lib/session", () => {
  const current = {
    token: "token",
    account: { uid: 1, username: "alice" },
  };
  return {
    useSession: () => ({
      profileId: "profile-1",
      current,
    }),
  };
});

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    request: vi.fn(),
  };
});

const mockedRequest = vi.mocked(request);

const bob = {
  uid: 2,
  username: "bob",
  avatar_url: null,
  last_message: "hello there",
  unread: 1,
  updated_at: "2026-12-18T10:00:00Z",
};

const carol = {
  uid: 3,
  username: "carol",
  avatar_url: null,
  last_message: "carol preview",
  unread: 0,
  updated_at: "2026-12-18T09:00:00Z",
};

function defaultApi(path: string, opts?: { method?: string; body?: unknown }) {
  if (path === "/api/emojis") {
    return Promise.resolve({
      items: [
        {
          id: 1,
          name: "smile",
          url: "https://example.test/smile.png",
          is_public: true,
          is_mine: false,
          created_at: "2026-12-18T09:00:00Z",
        },
      ],
    });
  }
  if (path === "/api/messages") {
    return Promise.resolve({ unread: 1, items: [bob, carol] });
  }
  if (path === "/api/messages/2") {
    if (opts?.method === "POST") {
      return Promise.resolve({
        message: {
          id: 9,
          mine: true,
          body: (opts.body as { content?: string } | undefined)?.content ?? "",
          created_at: "2026-12-18T10:05:00Z",
        },
      });
    }
    return Promise.resolve({
      user: { uid: 2, username: "bob", avatar_url: null },
      messages: [
        { id: 1, mine: false, body: "hi back :smile:", created_at: "2026-12-18T10:00:00Z" },
      ],
    });
  }
  if (path === "/api/messages/3") {
    return Promise.resolve({
      user: { uid: 3, username: "carol", avatar_url: null },
      messages: [
        { id: 2, mine: false, body: "carol message", created_at: "2026-12-18T09:00:00Z" },
      ],
    });
  }
  return Promise.resolve({});
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation(defaultApi);
});

afterEach(cleanup);

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/messages" element={<Messages />} />
        <Route path="/messages/:uid" element={<Messages />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("Messages page", () => {
  it("lists conversations with preview and unread count", async () => {
    const { container } = renderAt("/messages");
    expect(await screen.findByText("bob")).toBeTruthy();
    expect(screen.getByText("hello there")).toBeTruthy();
    expect(container.querySelector(".conversation-unread")?.textContent).toBe("1");
    expect(screen.getByText("选一个对话")).toBeTruthy();
  });

  it("shows a skeleton instead of the empty state while conversations load", async () => {
    const pending = deferred<{ unread: number; items: unknown[] }>();
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/messages") return pending.promise;
      return defaultApi(path, opts);
    });
    renderAt("/messages");
    expect(screen.queryByText("还没有对话")).toBeNull();
    expect(screen.getByRole("status").className).toContain("conversation-skeleton");
    pending.resolve({ unread: 1, items: [bob] });
    expect(await screen.findByText("bob")).toBeTruthy();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("shows a retry action when conversations fail to load", async () => {
    let fail = true;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/messages" && fail) {
        return Promise.reject(new ApiError(503, "unavailable", "私信列表暂时不可用"));
      }
      return defaultApi(path, opts);
    });
    renderAt("/messages");
    expect((await screen.findByRole("alert")).textContent).toContain("私信列表暂时不可用");
    expect(screen.queryByText("还没有对话")).toBeNull();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: /重试/ }));
    expect(await screen.findByText("bob")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("opens a thread, renders emoji and sends a message", async () => {
    renderAt("/messages/2");
    expect(await screen.findByText(/hi back/)).toBeTruthy();
    expect(screen.getByRole("link", { name: /hello there/ }).getAttribute("aria-current")).toBe("page");
    expect(await screen.findByAltText("smile")).toBeTruthy();
    const input = screen.getByLabelText("消息内容");
    fireEvent.change(input, { target: { value: "new message" } });
    fireEvent.submit(input.closest("form") as HTMLFormElement);
    expect(await screen.findByText("new message", {}, { timeout: 3000 })).toBeTruthy();
  });

  it("saves another user's message emoji to my own collection", async () => {
    let savedBody: unknown = null;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/emojis" && opts?.method === "POST") {
        savedBody = opts.body;
        return Promise.resolve({
          emoji: {
            id: 99,
            name: "smile",
            url: "https://example.test/smile.png",
            is_public: false,
            is_mine: true,
            created_at: "2026-12-18T10:06:00Z",
          },
        });
      }
      return defaultApi(path, opts);
    });

    renderAt("/messages/2");
    expect(await screen.findByText(/hi back/)).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "添加表情 smile" }));
    await waitFor(() =>
      expect(savedBody).toEqual({
        name: "smile",
        url: "https://example.test/smile.png",
        is_public: false,
      }),
    );
    expect(await screen.findByText("已添加表情 :smile:")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "添加表情 smile" })).toBeNull());
  });

  it("ignores repeated submits while a message is sending", async () => {
    const pendingSend = deferred<{ message: unknown }>();
    let postCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/messages/2" && opts?.method === "POST") {
        postCalls += 1;
        return pendingSend.promise;
      }
      return defaultApi(path, opts);
    });

    renderAt("/messages/2");
    expect(await screen.findByText(/hi back/)).toBeTruthy();
    const input = screen.getByLabelText("消息内容");
    fireEvent.change(input, { target: { value: "连点两次" } });
    const form = input.closest("form") as HTMLFormElement;
    fireEvent.submit(form);
    fireEvent.submit(form);
    await waitFor(() => expect(postCalls).toBe(1));
    expect((screen.getByRole("button", { name: "发送中" }) as HTMLButtonElement).disabled).toBe(true);

    pendingSend.resolve({
      message: { id: 10, mine: true, body: "连点两次", created_at: "2026-12-18T10:07:00Z" },
    });
    expect(await screen.findByText("连点两次", {}, { timeout: 3000 })).toBeTruthy();
    await waitFor(() => expect(screen.getByRole("button", { name: "发送" })).toBeTruthy());
  });

  it("lets a new thread send while an old thread send is still pending", async () => {
    const bobSend = deferred<{ message: unknown }>();
    let carolCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/messages/2" && opts?.method === "POST") return bobSend.promise;
      if (path === "/api/messages/3" && opts?.method === "POST") {
        carolCalls += 1;
        return Promise.resolve({
          message: { id: 11, mine: true, body: "发给 carol", created_at: "2026-12-18T10:08:00Z" },
        });
      }
      return defaultApi(path, opts);
    });

    renderAt("/messages/2");
    expect(await screen.findByText(/hi back/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText("消息内容"), { target: { value: "发给 bob" } });
    fireEvent.submit(screen.getByLabelText("消息内容").closest("form") as HTMLFormElement);
    fireEvent.click(screen.getByRole("link", { name: /carol/ }));
    expect(await screen.findByText("carol message")).toBeTruthy();

    const carolInput = screen.getByLabelText("消息内容");
    expect((screen.getByRole("button", { name: "发送" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(carolInput, { target: { value: "发给 carol" } });
    const carolButton = screen.getByRole("button", { name: "发送" }) as HTMLButtonElement;
    expect(carolButton.disabled).toBe(false);
    fireEvent.submit(carolInput.closest("form") as HTMLFormElement);
    expect(await screen.findByText("发给 carol", {}, { timeout: 3000 })).toBeTruthy();
    expect(carolCalls).toBe(1);

    bobSend.resolve({
      message: { id: 12, mine: true, body: "发给 bob", created_at: "2026-12-18T10:09:00Z" },
    });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.getByText("carol message")).toBeTruthy();
  });

  it("does not show an old thread send failure on the newly opened thread", async () => {
    const pendingSend = deferred<{ message: unknown }>();
    let postCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/messages/2" && opts?.method === "POST") {
        postCalls += 1;
        return pendingSend.promise;
      }
      return defaultApi(path, opts);
    });

    renderAt("/messages/2");
    expect(await screen.findByText(/hi back/)).toBeTruthy();
    const input = screen.getByLabelText("消息内容");
    fireEvent.change(input, { target: { value: "旧对话消息" } });
    fireEvent.submit(input.closest("form") as HTMLFormElement);
    await waitFor(() => expect(postCalls).toBe(1));

    fireEvent.click(screen.getByRole("link", { name: /carol/ }));
    expect(await screen.findByText("carol message")).toBeTruthy();

    pendingSend.reject(new ApiError(503, "unavailable", "旧对话发送失败"));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByText("旧对话发送失败")).toBeNull();
    expect(screen.getByText("carol message")).toBeTruthy();
  });
});
