import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CardGridSkeleton, ListRowsSkeleton, LoadError, PageLoading } from "./Feedback";

afterEach(cleanup);

describe("Feedback components", () => {
  it("exposes accessible loading placeholders", () => {
    render(
      <>
        <CardGridSkeleton count={3} />
        <ListRowsSkeleton rows={2} />
      </>,
    );
    expect(document.querySelectorAll(".video-card.skeleton").length).toBe(3);
    expect(document.querySelectorAll(".list-skeleton-row").length).toBe(2);
    expect(screen.getAllByRole("status").length).toBe(2);
  });

  it("shows a page-sized fallback while a route chunk loads", () => {
    render(<PageLoading />);
    expect(screen.getByRole("status", { name: "正在载入页面" })).toBeTruthy();
    expect(document.querySelectorAll(".page-loading .video-card.skeleton").length).toBe(4);
  });

  it("renders an error message with a working retry action", () => {
    const onRetry = vi.fn();
    render(<LoadError title="加载失败" message="网络不可用" onRetry={onRetry} />);
    expect(screen.getByRole("alert").textContent).toContain("加载失败");
    expect(screen.getByText("网络不可用")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});
