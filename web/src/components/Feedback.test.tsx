import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  CardGridSkeleton,
  FormSkeleton,
  InlineError,
  ListRowsSkeleton,
  LoadError,
  PageLoading,
  TableSkeleton,
} from "./Feedback";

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

  it("shows form and table skeletons with accessible names", () => {
    const { rerender } = render(<FormSkeleton />);
    expect(screen.getByRole("status", { name: "正在读取稿件" })).toBeTruthy();
    expect(document.querySelectorAll(".form-skeleton-card").length).toBe(2);
    rerender(<TableSkeleton rows={4} label="正在读取后台数据" />);
    expect(screen.getByRole("status", { name: "正在读取后台数据" })).toBeTruthy();
    expect(document.querySelectorAll(".table-skeleton-row").length).toBe(4);
  });

  it("renders an inline error strip with a retry action", () => {
    const retry = vi.fn();
    render(<InlineError message="刷新失败" onRetry={retry} busy />);
    expect(screen.getByRole("alert").textContent).toContain("刷新失败");
    const button = screen.getByRole("button", { name: /重试中/ }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    expect(retry).not.toHaveBeenCalled();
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
