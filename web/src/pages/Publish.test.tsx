import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request, type SourcePreview } from "../lib/api";
import Publish from "./Publish";

const sessionState = vi.hoisted(() => ({
  site: null as { parsing_enabled?: boolean } | null,
}));

vi.mock("../lib/session", () => {
  const current = { token: "token", account: { uid: 1, global_settings: {} } };
  return {
    useSession: () => ({
      current,
      profileId: "profile-1",
      site: sessionState.site,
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

function preview(id: string, title: string, url: string): SourcePreview {
  return {
    platform: "direct",
    video_id: "v1",
    source_url: url,
    title,
    description: "",
    cover_url: "",
    author_name: "作者",
    author_avatar: "",
    author_bio: "",
    duration_seconds: 30,
    stats: { view: 1, like: 0, comment: 0, share: 0, favorite: 0, coin: 0 },
    streams: [],
    expires_at: "",
    parse_id: id,
  };
}

beforeEach(() => {
  sessionState.site = null;
  mockedRequest.mockReset();
  mockedRequest.mockResolvedValue({});
});

afterEach(cleanup);

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/publish"]}>
      <Routes>
        <Route path="/publish" element={<Publish />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("Publish page", () => {
  it("ignores a slow parse response after the URL is changed and parsed again", async () => {
    const first = deferred<SourcePreview>();
    let parseCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { body?: unknown }) => {
      if (path === "/api/videos/parse") {
        parseCalls += 1;
        const url = (opts?.body as { url: string }).url;
        if (url === "https://a.test/1") return first.promise;
        return Promise.resolve(preview("parse-b", "B 标题", url));
      }
      return Promise.resolve({});
    });

    renderPage();
    const urlInput = screen.getByLabelText("视频地址") as HTMLInputElement;
    fireEvent.change(urlInput, { target: { value: "https://a.test/1" } });
    fireEvent.click(screen.getByRole("button", { name: "解析" }));
    await waitFor(() => expect(parseCalls).toBe(1));

    fireEvent.change(urlInput, { target: { value: "https://b.test/2" } });
    fireEvent.click(screen.getByRole("button", { name: "解析" }));
    expect(await screen.findByDisplayValue("B 标题")).toBeTruthy();

    first.resolve(preview("parse-a", "A 标题", "https://a.test/1"));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect((screen.getByLabelText("标题") as HTMLInputElement).value).toBe("B 标题");
    expect(screen.queryByDisplayValue("A 标题")).toBeNull();
  });

  it("sends only one publish request when the form is submitted twice", async () => {
    const published = deferred<{ video: { id: number; title: string } }>();
    let postCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/videos/parse") {
        return Promise.resolve(preview("parse-1", "可发布", String((opts?.body as { url: string }).url)));
      }
      if (path === "/api/videos" && opts?.method === "POST") {
        postCalls += 1;
        return published.promise;
      }
      return Promise.resolve({});
    });

    renderPage();
    const urlInput = screen.getByLabelText("视频地址");
    fireEvent.change(urlInput, { target: { value: "https://a.test/1" } });
    fireEvent.click(screen.getByRole("button", { name: "解析" }));
    expect(await screen.findByDisplayValue("可发布")).toBeTruthy();

    const form = urlInput.closest("form") as HTMLFormElement;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(postCalls).toBe(1);

    published.resolve({ video: { id: 9, title: "可发布" } });
    expect(await screen.findByText("已发布")).toBeTruthy();
  });

  it("disables source parsing when the deployment switch is off", async () => {
    sessionState.site = { parsing_enabled: false };
    renderPage();
    expect(screen.getByText(/本站暂时关闭了源解析/)).toBeTruthy();
    expect((screen.getByLabelText("视频地址") as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "解析" }) as HTMLButtonElement).disabled).toBe(true);
  });
});
