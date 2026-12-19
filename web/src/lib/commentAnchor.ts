export const ANCHOR_MAX_PAGE = 5;

type AnchorState = {
  target: number;
  loadedIDs: Iterable<number>;
  loadedCount: number;
  total: number;
  page: number;
  busy: boolean;
};

export function hasAnchorComment(target: number, comments: Iterable<{ id: number }>): boolean {
  if (!target) return false;
  for (const comment of comments) {
    if (comment.id === target) return true;
  }
  return false;
}

export function shouldLoadAnchorPage(state: AnchorState): boolean {
  if (!state.target || state.busy) return false;
  if (state.page >= ANCHOR_MAX_PAGE) return false;
  if (state.loadedCount >= state.total) return false;
  for (const id of state.loadedIDs) {
    if (id === state.target) return false;
  }
  return true;
}
