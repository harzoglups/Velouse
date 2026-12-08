/// <reference types="@sveltejs/kit" />
/// <reference no-default-lib="true"/>
/// <reference lib="esnext" />
/// <reference lib="webworker" />
// Offline-capable shell: app files cached at install, API network-first with
// cache fallback, map tiles left to the browser (HTTP Range requests).
import { immutable, assets } from '$app/manifest';
import { version } from '$app/env';

const sw = self as unknown as ServiceWorkerGlobalScope;
const CACHE = `velouse-${version}`;
const abs = (p: string) => '/' + p.replace(/^\//, '');
const SHELL = ['/', ...immutable.map((f) => abs(f.path)), ...assets.map((f) => abs(String(f.path)))];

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

	if (url.pathname.startsWith('/api/')) {
		event.respondWith(
			fetch(req)
				.then((res) => {
					if (res.ok) {
						const copy = res.clone();
						caches.open(CACHE).then((c) => c.put(req, copy));
					}
					return res;
				})
				.catch(async () => (await caches.match(req)) ?? Response.error())
		);
		return;
	}

	event.respondWith(
		(async () => {
			const cached = await caches.match(req);
			if (cached) return cached;
			try {
				return await fetch(req);
			} catch {
				// offline navigation: serve the app shell
				return (await caches.match('/')) ?? (await caches.match('/index.html')) ?? Response.error();
			}
		})()
	);
});
