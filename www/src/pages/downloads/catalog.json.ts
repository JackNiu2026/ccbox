import hosted from '../../data/release.json';
import { published } from '../../lib/release';

export const prerender = true;

export function GET() {
  // Manual downloads must not clear the existing desktop update feed.
  const feed = published.editions && !published.updateAssets?.length ? hosted : published;
  const releases = feed.updateAssets?.length
    ? [{ tag_name: `v${feed.version}`, assets: feed.updateAssets }]
    : [];
  return new Response(JSON.stringify(releases), {
    headers: { 'Content-Type': 'application/json; charset=utf-8' },
  });
}
