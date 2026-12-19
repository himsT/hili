import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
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
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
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

  it("previews markdown through the server sanitizer and returns to editing", async () => {
    const pending = deferred<{ html: string; image_count: number }>();
    let previewBody: unknown = null;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/posts/preview" && opts?.method === "POST") {
        previewBody = opts.body;
        return pending.promise;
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
    const body = screen.getByLabelText("正文") as HTMLTextAreaElement;
    fireEvent.change(body, { target: { value: "# 标题\n\n**加粗**" } });
    fireEvent.click(screen.getByRole("tab", { name: "预览" }));
    await waitFor(() => expect(previewBody).toEqual({ body_md: "# 标题\n\n**加粗**" }), { timeout: 2000 });
    expect(screen.getByText("正在更新预览…")).toBeTruthy();
    expect(body.hidden).toBe(true);

    pending.resolve({ html: "<h1>标题</h1><p><strong>加粗</strong></p>", image_count: 0 });
    await waitFor(() =>
      expect(document.querySelector(".post-preview .prose h1")?.textContent).toBe("标题"),
    );
    expect(document.querySelector(".post-preview .prose strong")?.textContent).toBe("加粗");
    expect(screen.queryByText("正在更新预览…")).toBeNull();

    fireEvent.click(screen.getByRole("tab", { name: "编辑" }));
    expect(body.hidden).toBe(false);
    expect(document.querySelector(".post-preview")).toBeNull();
  });

  it("shows a loading skeleton and retries an edit load after failure", async () => {
    const first = deferred<{ post: Record<string, unknown> }>();
    let loads = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/posts/12") {
        loads += 1;
        if (loads === 1) return first.promise;
        return Promise.resolve({
          post: {
            id: 12,
            content_type: "text",
            title: "已存文章",
            body_md: "正文",
            cover_url: null,
            description: null,
            publish_at: null,
          },
        });
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter initialEntries={["/publish/post/12"]}>
        <Routes>
          <Route path="/publish/post/:id" element={<PublishPost />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole("status", { name: "正在读取稿件" })).toBeTruthy();
    expect(screen.queryByLabelText("标题")).toBeNull();

    first.reject(new ApiError(503, "unavailable", "稿件服务暂不可用"));
    expect(await screen.findByText("没能读取稿件")).toBeTruthy();
    expect(screen.getByText("稿件服务暂不可用")).toBeTruthy();
    expect(screen.queryByLabelText("标题")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    const title = (await screen.findByLabelText("标题")) as HTMLInputElement;
    expect(title.value).toBe("已存文章");
    expect(loads).toBe(2);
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
