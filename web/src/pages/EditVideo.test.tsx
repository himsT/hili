import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
import EditVideo from "./EditVideo";

vi.mock("../lib/session", () => {
  const current = { token: "token", account: { uid: 1 } };
  return {
    useSession: () => ({ current, profileId: "profile-1", site: null }),
  };
});

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return { ...actual, request: vi.fn() };
});

const mockedRequest = vi.mocked(request);

const draft = {
  id: 7,
  title: "本站标题",
  cover_url: "https://example.test/current.jpg",
  description: "本站简介",
  author_name: "本站作者",
  source_platform: "bilibili",
  source_title: "源标题",
  source_cover_url: "https://example.test/source.jpg",
  source_description: "源简介",
  source_author_name: "源作者",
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

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
    if (path === "/api/videos/7/manage" && opts?.method === "PATCH") {
      const body = opts.body as {
        title: string;
        cover_url: string;
        description: string;
        author_name: string;
      };
      return Promise.resolve({
        video: {
          ...draft,
          title: body.title,
          cover_url: body.cover_url || draft.source_cover_url,
          description: body.description || draft.source_description,
          author_name: body.author_name || draft.source_author_name,
        },
      });
    }
    if (path === "/api/videos/7/manage") return Promise.resolve({ video: draft });
    return Promise.resolve({});
  });
});

afterEach(cleanup);

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/publish/video/:id" element={<EditVideo />} />
        <Route path="/publish/video" element={<EditVideo />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("EditVideo page", () => {
  it("loads the video metadata and saves trimmed overrides", async () => {
    renderAt("/publish/video/7");
    const title = (await screen.findByLabelText("标题")) as HTMLInputElement;
    expect(title.value).toBe("本站标题");
    expect(screen.getByText("源平台信息")).toBeTruthy();
    expect((screen.getByLabelText("作者名") as HTMLInputElement).value).toBe("本站作者");
    expect((screen.getByLabelText("简介") as HTMLTextAreaElement).value).toBe("本站简介");

    fireEvent.change(title, { target: { value: "  新标题  " } });
    fireEvent.change(screen.getByLabelText("封面地址"), { target: { value: " https://example.test/new.jpg " } });
    fireEvent.change(screen.getByLabelText("简介"), { target: { value: " 新简介 " } });
    fireEvent.change(screen.getByLabelText("作者名"), { target: { value: " 新作者 " } });
    fireEvent.submit(title.closest("form") as HTMLFormElement);

    await waitFor(() =>
      expect(mockedRequest).toHaveBeenCalledWith(
        "/api/videos/7/manage",
        expect.objectContaining({
          method: "PATCH",
          body: {
            title: "新标题",
            cover_url: "https://example.test/new.jpg",
            description: "新简介",
            author_name: "新作者",
            tags: [],
          },
        }),
      ),
    );
    expect(await screen.findByText("已保存")).toBeTruthy();
    expect((screen.getByLabelText("标题") as HTMLInputElement).value).toBe("新标题");
    expect((screen.getByRole("button", { name: /保存修改/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("restores source metadata and can undo edits", async () => {
    renderAt("/publish/video/7");
    await screen.findByLabelText("标题");
    fireEvent.click(screen.getByRole("button", { name: /恢复源平台信息/ }));
    expect((screen.getByLabelText("标题") as HTMLInputElement).value).toBe("源标题");
    expect((screen.getByLabelText("作者名") as HTMLInputElement).value).toBe("源作者");
    expect((screen.getByLabelText("封面地址") as HTMLInputElement).value).toBe("https://example.test/source.jpg");

    fireEvent.click(screen.getByRole("button", { name: "撤销改动" }));
    expect((screen.getByLabelText("标题") as HTMLInputElement).value).toBe("本站标题");
    expect((screen.getByRole("button", { name: "撤销改动" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("does not submit twice and shows server errors", async () => {
    const pending = deferred<{ video: typeof draft }>();
    let patches = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/videos/7/manage" && opts?.method === "PATCH") {
        patches += 1;
        return pending.promise;
      }
      if (path === "/api/videos/7/manage") return Promise.resolve({ video: draft });
      return Promise.resolve({});
    });

    renderAt("/publish/video/7");
    const title = await screen.findByLabelText("标题");
    fireEvent.change(title, { target: { value: "改动" } });
    const form = title.closest("form") as HTMLFormElement;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(patches).toBe(1);
    pending.resolve({ video: { ...draft, title: "改动" } });
    expect(await screen.findByText("已保存")).toBeTruthy();
  });

  it("shows a loading skeleton and retries after a load failure", async () => {
    const first = deferred<{ video: typeof draft }>();
    let loads = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/videos/7/manage") {
        loads += 1;
        if (loads === 1) return first.promise;
        return Promise.resolve({ video: draft });
      }
      return Promise.resolve({});
    });

    renderAt("/publish/video/7");
    expect(screen.getByRole("status", { name: "正在读取稿件" })).toBeTruthy();
    expect(screen.queryByLabelText("标题")).toBeNull();

    first.reject(new ApiError(503, "unavailable", "稿件服务暂不可用"));
    expect(await screen.findByText("没能读取稿件")).toBeTruthy();
    expect(screen.getByText("稿件服务暂不可用")).toBeTruthy();
    expect(screen.queryByLabelText("标题")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    const title = (await screen.findByLabelText("标题")) as HTMLInputElement;
    expect(title.value).toBe("本站标题");
    expect(loads).toBe(2);
  });

  it("rejects invalid ids without calling the API", async () => {
    renderAt("/publish/video/bad");
    expect(await screen.findByText("稿件 ID 无效")).toBeTruthy();
    expect(mockedRequest).not.toHaveBeenCalled();
  });
});
