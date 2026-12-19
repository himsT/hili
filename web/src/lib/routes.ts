const AUTH_PATHS = ["/login", "/register", "/forgot-password", "/reset-password", "/verify-email"];

export function isAuthPath(pathname: string): boolean {
  return AUTH_PATHS.includes(pathname);
}

// Pages that can be read without an account. Anything else redirects to login
// with a next= parameter and returns here after signing in.
export function isPublicPath(pathname: string): boolean {
  return (
    pathname === "/" ||
    pathname === "/about" ||
    isAuthPath(pathname) ||
    pathname.startsWith("/v/") ||
    pathname.startsWith("/u/") ||
    pathname.startsWith("/rank")
  );
}
