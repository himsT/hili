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

afterEach(() => {
  cleanup();
  localStorage.clear();
});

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
    expect(localStorage.getItem("hili.post_draft.v1.1")).toBeNull();
  });

  it("restores, updates and discards a locally saved post draft", async () => {
    localStorage.setItem(
      "hili.post_draft.v1.1",
      JSON.stringify({
        type: "image_text",
        title: "恢复标题",
        cover: "https://example.test/cover.jpg",
        description: "恢复简介",
        body: "恢复正文",
        publishAt: "",
      }),
    );
    render(
      <MemoryRouter initialEntries={["/publish/post"]}>
        <Routes>
          <Route path="/publish/post" element={<PublishPost />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText(/已恢复上次未发布的草稿/)).toBeTruthy();
    const title = screen.getByLabelText("标题") as HTMLInputElement;
    expect(title.value).toBe("恢复标题");
    expect(screen.getByRole("radio", { name: /图文稿/ }).getAttribute("aria-checked")).toBe("true");
    expect((screen.getByLabelText("封面地址") as HTMLInputElement).value).toBe("https://example.test/cover.jpg");

    fireEvent.change(title, { target: { value: "改过的标题" } });
    await waitFor(() => {
      const saved = JSON.parse(localStorage.getItem("hili.post_draft.v1.1") ?? "{}");
      expect(saved.title).toBe("改过的标题");
      expect(saved.type).toBe("image_text");
    });

    fireEvent.click(screen.getByRole("button", { name: "丢弃草稿" }));
    expect(title.value).toBe("");
    expect(localStorage.getItem("hili.post_draft.v1.1")).toBeNull();
    expect(screen.queryByText(/已恢复上次未发布的草稿/)).toBeNull();
  });
});
