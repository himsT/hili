import { useEffect } from "react";
import { useSession } from "./session";

export function useDocumentTitle(title?: string | null) {
  const { site } = useSession();
  const siteName = site?.site_name?.trim() ?? "";
  useEffect(() => {
    if (!title) return;
    const next = siteName ? `${title} · ${siteName}` : title;
    if (document.title !== next) document.title = next;
  }, [title, siteName]);
}
