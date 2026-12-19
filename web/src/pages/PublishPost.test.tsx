import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request } from "../lib/api";
import PublishPost from "./PublishPost";

vi.mock("../lib/session", () => {
  const current = { token: "token", account: { uid: 1 } };
  return {
    useSession: () => ({
      current,
      profileId: "profile-1",
      site: null,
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

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockResolvedValue({});
});

afterEach(cleanup);

describe("PublishPost page", () => {
  it("sends only one create request when the form is submitted twice", async () => {
    const created = deferred<{ video: { id: number; title: string } }>();
    let postCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path === "/api/posts" && opts?.method === "POST") {
        postCalls += 1;
        return created.promise;
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter initialEntries={["/publish/post"]}>
        <Routes>
          <Route path="/publish/post" element={<PublishPost />} />
        </Routes>
      </MemoryRouter>,
    );

    const title = screen.getByLabelText("标题") as HTMLInputElement;
    const body = screen.getByLabelText("正文") as HTMLTextAreaElement;
    fireEvent.change(title, { target: { value: "一篇文章" } });
    fireEvent.change(body, { target: { value: "正文内容" } });
    const form = title.closest("form") as HTMLFormElement;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(postCalls).toBe(1);

    created.resolve({ video: { id: 12, title: "一篇文章" } });
    expect(await screen.findByText("已发布")).toBeTruthy();
    await waitFor(() => expect(screen.getByRole("button", { name: /发布/ })).toBeTruthy());
  });
});
