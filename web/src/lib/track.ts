// Anonymous audience measurement (docs/DECISIONS.md D27): no cookie, no
// identifier; the server only keeps daily aggregated counters.
// Nothing is sent when the browser asks not to be tracked (DNT / GPC) or when
// the site owner excluded this browser from the /admin page.

const NO_TRACK_KEY = 'velouse.notrack';
let entry = true; // first page of this visit (page load)

export function isExcluded(): boolean {
	try {
		return localStorage.getItem(NO_TRACK_KEY) === '1';
	} catch {
		return false;
	}
}

export function setExcluded(on: boolean) {
	try {
		if (on) localStorage.setItem(NO_TRACK_KEY, '1');
		else localStorage.removeItem(NO_TRACK_KEY);
	} catch {
		/* private mode */
	}
}

function disabled(): boolean {
	const nav = navigator as Navigator & { globalPrivacyControl?: boolean };
	return nav.doNotTrack === '1' || nav.globalPrivacyControl === true || isExcluded();
}

function send(body: object) {
	if (disabled()) return;
	try {
		navigator.sendBeacon('/api/hit', new Blob([JSON.stringify(body)], { type: 'application/json' }));
	} catch {
		/* never break the page for statistics */
	}
}

/** Page view; /station/123 is counted as /station (the station itself is an event). */
export function pageview(pathname: string) {
	if (pathname.startsWith('/admin')) return;
	const p = pathname.startsWith('/station/') ? '/station' : pathname;
	const nav = navigator as Navigator & { standalone?: boolean };
	send({
		k: 'pv',
		p,
		entry,
		r: entry ? document.referrer : '',
		w: entry ? window.innerWidth : 0,
		s: entry && (matchMedia('(display-mode: standalone)').matches || nav.standalone === true)
	});
	entry = false;
}

/** Usage event with a few allowed values (checked again by the server). */
export function event(name: 'trip' | 'station' | 'place' | 'map', data: Record<string, string>) {
	send({ k: 'ev', e: name, d: data });
}
