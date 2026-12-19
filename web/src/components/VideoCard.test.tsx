import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it } from "vitest";
import { VideoCard } from "./VideoCard";
import type { FeedVideo } from "../lib/api";

afterEach(cleanup);

const base: FeedVideo = {
  id: 7,
  content_type: "video",
  title: "测试视频标题",
  cover_url: "https://cdn.example/cover.jpg",
  description: null,
  author_name: "测试作者",
  source_platform: "bilibili",
  duration_seconds: 125,
  views: 12345,
  created_at: "2026-12-18T00:00:00Z",
};

function renderCard(video: FeedVideo) {
  return render(
    <MemoryRouter>
      <VideoCard video={video} />
    </MemoryRouter>,
  );
}

describe("VideoCard", () => {
  it("links to the detail page and shows meta", () => {
    const { container } = renderCard(base);
    const link = screen.getByRole("link");
    expect(link.getAttribute("href")).toBe("/v/7");
    expect(screen.getByText("测试视频标题")).toBeTruthy();
    expect(screen.getByText("测试作者")).toBeTruthy();
    expect(screen.getByText("2:05")).toBeTruthy();
    const img = container.querySelector("img");
    expect(img).toBeTruthy();
    expect(img?.getAttribute("loading")).toBe("lazy");
    expect(img?.getAttribute("decoding")).toBe("async");
  });

  it("marks above-the-fold covers as high priority", () => {
    const { container } = render(
      <MemoryRouter>
        <VideoCard video={base} priority />
      </MemoryRouter>,
    );
    const img = container.querySelector("img");
    expect(img?.getAttribute("loading")).toBe("eager");
    expect(img?.getAttribute("fetchpriority")).toBe("high");
  });

  it("shows a document placeholder for text posts", () => {
    const { container } = renderCard({
      ...base,
      content_type: "text",
      source_platform: null,
      cover_url: null,
      description: "一段简介",
      duration_seconds: 0,
    });
    expect(screen.getByText("文字稿")).toBeTruthy();
    expect(screen.getByText("一段简介")).toBeTruthy();
    expect(container.querySelector("img")).toBeNull();
  });

  it("falls back to the play placeholder when the cover fails", () => {
    const { container, getByText } = renderCard(base);
    const img = container.querySelector("img") as HTMLImageElement;
    fireEvent.error(img);
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector(".thumb-empty")).toBeTruthy();
    expect(getByText("测试视频标题")).toBeTruthy();
  });
});
