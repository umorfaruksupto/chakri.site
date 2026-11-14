/**
 * Whether a page owns a sticky call to action anchored to the bottom of a narrow
 * viewport — currently the job page's mobile Apply bar.
 */
export function ownsMobileStickyCta(pathname: string): boolean {
  return /^\/jobs\/[^/]+$/.test(pathname);
}
