import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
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
    request: vi.fn((path: string, opts?: { method?: string; body?: { content?: string } }) => {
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
        return Promise.resolve({
          unread: 1,
          items: [
            {
              uid: 2,
              username: "bob",
              avatar_url: null,
              last_message: "hello there",
              unread: 1,
              updated_at: "2026-12-18T10:00:00Z",
            },
          ],
        });
      }
      if (path === "/api/messages/2") {
        if (opts?.method === "POST") {
          return Promise.resolve({
            message: {
              id: 9,
              mine: true,
              body: opts.body?.content ?? "",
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
      return Promise.resolve({});
    }),
  };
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

  it("opens a thread, renders emoji and sends a message", async () => {
    renderAt("/messages/2");
    expect(await screen.findByText(/hi back/)).toBeTruthy();
    expect(await screen.findByAltText("smile")).toBeTruthy();
    const input = screen.getByLabelText("消息内容");
    fireEvent.change(input, { target: { value: "new message" } });
    fireEvent.submit(input.closest("form") as HTMLFormElement);
    expect(await screen.findByText("new message", {}, { timeout: 3000 })).toBeTruthy();
  });
});
