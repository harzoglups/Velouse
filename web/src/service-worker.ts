/// <reference types="@sveltejs/kit" />
/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />
// Offline-capable: hashed build files cache-first, pages and API network-first
// (cache only when offline), map tiles left to the browser (HTTP Range requests).
import { immutable, assets } from '$app/manifest';
import { version } from '$app/env';

const sw = self as unknown as ServiceWorkerGlobalScope;
const CACHE = `velouse-${version}`;
const abs = (p: string) => '/' + p.replace(/^\//, '');
const SHELL = ['/', ...immutable.map((f) => abs(f.path)), ...assets.map((f) => abs(String(f.path))).filter((p) => p !== '/og.png')]; // share image: crawlers only

sw.addEventListener('install', (event) => {
	event.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => sw.skipWaiting()));
});

sw.addEventListener('activate', (event) => {
	event.waitUntil(
		caches
			.keys()
			.then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
			.then(() => sw.clients.claim())
	);
});

sw.addEventListener('fetch', (event) => {
	const req = event.request;
	const url = new URL(req.url);
	if (req.method !== 'GET' || url.origin !== location.origin || url.pathname.startsWith('/tiles/')) return;

	// Hashed build files never change: cache first.
	if (url.pathname.startsWith('/_app/immutable/')) {
		event.respondWith(caches.match(req).then((cached) => cached ?? fetch(req)));
		return;
	}

	// Everything else (pages, API, manifest, icons): network first so a new
	// deployment is visible at once; the cache only serves when offline.
	const isPage = req.mode === 'navigate';
	event.respondWith(
		fetch(req)
			.then((res) => {
				if (res.ok && (isPage || url.pathname.startsWith('/api/'))) {
					const copy = res.clone();
					caches.open(CACHE).then((c) => c.put(isPage ? '/' : req, copy));
				}
				return res;
			})
			.catch(async () => {
				const cached = await caches.match(isPage ? '/' : req);
				return cached ?? Response.error();
			})
	);
});
