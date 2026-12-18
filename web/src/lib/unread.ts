export const UNREAD_REFRESH_EVENT = "hili:unread-refresh";

export function refreshUnreadBadges() {
  window.dispatchEvent(new Event(UNREAD_REFRESH_EVENT));
}
