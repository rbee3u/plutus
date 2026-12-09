/** The scroll/filter memory key for one portfolio list view; null elsewhere. */
export function portfolioViewStateKey(userId: string | undefined, pathname: string): string | null {
  const route = pathname.match(
    /^\/p\/([^/]+)\/(?:holdings\/(balances|futures|earn|dual-investment|loans)|risk\/(exposure))$/,
  );
  if (!userId || !route) return null;
  const view = route[2] ?? `risk-${route[3]}`;
  return JSON.stringify([userId, route[1], view]);
}
