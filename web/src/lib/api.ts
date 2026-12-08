// Typed client for the Velouse HTTP API (docs/API.md).

export type Ratio = number | null;

export interface Live {
	mech: number;
	elec: number;
	docks: number;
	disabled: number;
	renting: boolean;
	returning: boolean;
	connected: boolean;
}

export interface Station {
	id: string;
	name: string;
	address: string;
	lat: number;
	lon: number;
	capacity: number;
	bonus: boolean;
	live: Live | null;
}

export interface Meta {
	days_used: number;
	resolution_s: number[] | null;
}

export interface TripSlot {
	start: string;
	bike_ok: Ratio;
	dock_ok: Ratio;
	trip_ok: Ratio;
	dep_stations: Record<string, Ratio>;
	arr_stations: Record<string, Ratio>;
	coverage: number;
}

export interface TripResult {
	meta: Meta;
	slots: TripSlot[];
}

export interface HeatmapResult {
	meta: Meta;
	rows: { weekday: number; values: Ratio[] }[];
}

export interface MonthlyResult {
	meta: Meta;
	months: { month: string; ok: Ratio; coverage: number }[];
}

/** Analysis period, counted back from yesterday (the last complete day). */
export type Period = 'all' | '12m' | '6m' | '3m' | '1m' | '1w';

export const PERIODS: { value: Period; label: string; short: string; days: number }[] = [
	{ value: 'all', label: 'Tout l’historique', short: 'tout l’historique', days: 0 },
	{ value: '12m', label: '12 derniers mois', short: '12 derniers mois', days: 365 },
	{ value: '6m', label: '6 derniers mois', short: '6 derniers mois', days: 182 },
	{ value: '3m', label: '3 derniers mois', short: '3 derniers mois', days: 91 },
	{ value: '1m', label: 'Dernier mois', short: 'dernier mois', days: 30 },
	{ value: '1w', label: 'Dernière semaine', short: 'dernière semaine', days: 7 }
];

/** Below this many analysed days, results are flagged as unreliable. */
export const FEW_DAYS = 15;

function isoDay(d: Date): string {
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** First day (YYYY-MM-DD) of a period ending yesterday. */
export function periodStart(p: Period): string {
	const def = PERIODS.find((x) => x.value === p);
	if (!def || !def.days) return HISTORY_START;
	const d = new Date();
	d.setDate(d.getDate() - def.days);
	return isoDay(d);
}

export interface Filters {
	days: string; // "1-5", "6-7", "all"
	min: number;
	type: 'any' | 'electric';
	period: Period;
}

export const HISTORY_START = '2023-08-01';

// Service area: stations outside (workshops, test terminals) are hidden.
const AREA = { minLat: 43.45, maxLat: 43.8, minLon: 1.2, maxLon: 1.7 };

async function get<T>(path: string, params: Record<string, string | number | undefined> = {}): Promise<T> {
	const q = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') q.set(k, String(v));
	const url = q.size ? `${path}?${q}` : path;
	const res = await fetch(url);
	if (!res.ok) {
		const body = await res.json().catch(() => ({}));
		throw new Error(body.error ?? `HTTP ${res.status}`);
	}
	return res.json();
}

function common(f: Filters) {
	return {
		days: f.days,
		min: f.min > 1 ? f.min : undefined,
		type: f.type === 'electric' ? 'electric' : undefined,
		from: f.period === '12m' ? undefined : periodStart(f.period)
	};
}

export async function fetchStations(): Promise<{ updated_at: string; stations: Station[] }> {
	const data = await get<{ updated_at: string; stations: Station[] }>('/api/stations');
	data.stations = data.stations.filter(
		(s) => s.lat >= AREA.minLat && s.lat <= AREA.maxLat && s.lon >= AREA.minLon && s.lon <= AREA.maxLon
	);
	return data;
}

export function fetchTrip(dep: string[], arr: string[], depart: string, ride: number, f: Filters) {
	return get<TripResult>('/api/trip', {
		dep: dep.join(','),
		arr: arr.join(','),
		depart,
		ride,
		slot: 15,
		...common(f)
	});
}

export function fetchHeatmap(id: string, mode: 'bikes' | 'docks', f: Filters) {
	const c = common(f);
	return get<HeatmapResult>(`/api/stations/${id}/heatmap`, { mode, min: c.min, type: c.type, from: c.from, slot: 60 });
}

export function fetchMonthly(id: string, mode: 'bikes' | 'docks', range: string, f: Filters) {
	const c = common(f);
	return get<MonthlyResult>(`/api/stations/${id}/monthly`, { mode, range, days: f.days, min: c.min, type: c.type });
}

export interface Place {
	name: string;
	kind: string;
	category: string;
	lat: number;
	lon: number;
}

export async function fetchPlaces(q: string, signal?: AbortSignal): Promise<Place[]> {
	const res = await fetch(`/api/places?${new URLSearchParams({ q, limit: '6' })}`, { signal });
	if (res.status === 404) return []; // index not installed
	if (!res.ok) throw new Error(`HTTP ${res.status}`);
	return (await res.json()).places;
}

export interface RideEstimate {
	minutes: number;
	source: 'routes' | 'estimate';
	distance_km?: number;
}

export function fetchRide(dep: string[], arr: string[]) {
	return get<RideEstimate>('/api/ride', { dep: dep.join(','), arr: arr.join(',') });
}
