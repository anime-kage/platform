import type { RequestHandler } from './$types';
import { publicSeriesList } from '$lib/server/api';

// Only what a guest can actually open: the front page and the series pages
// marked public. Every other URL answers a guest with a redirect to the front
// door, and a sitemap full of those would only teach a crawler to distrust it.
export const GET: RequestHandler = async ({ fetch, url }) => {
  const series = await publicSeriesList(fetch).catch(() => []);
  const entry = (loc: string, lastmod?: string) =>
    `  <url><loc>${url.origin}${loc}</loc>${lastmod ? `<lastmod>${lastmod.slice(0, 10)}</lastmod>` : ''}</url>`;
  const body = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    entry('/'),
    ...series.map((s) => entry(`/anime/${s.slug}`, s.updatedAt)),
    '</urlset>'
  ].join('\n');
  return new Response(body, {
    headers: { 'Content-Type': 'application/xml; charset=utf-8', 'Cache-Control': 'public, max-age=3600' }
  });
};
