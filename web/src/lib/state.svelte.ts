import { fetchStations, PERIODS, type Filters, type Period, type Station } from './api';

const STORAGE_KEY = 'velouse.trip.v1';

/** The user's trip, mirrored in the URL (shareable) and in localStorage. */
export class Trip {
	dep = $state<string[]>([]);
	arr = $state<string[]>([]);
	go = $state('07:00-09:00');
	back = $state('16:00-20:00');
	withBack = $state(true);
	ride = $state(20);
	// true: the ride time follows the estimate; false: set by hand with the slider
	rideAuto = $state(true);
	filters = $state<Filters>({ days: '1-5', min: 1, type: 'any', period: '12m' });

	get ready() {
		return this.dep.length > 0 && this.arr.length > 0;
	}

	toQuery(): URLSearchParams {
		const q = new URLSearchParams();
		if (this.dep.length) q.set('dep', this.dep.join(','));
		if (this.arr.length) q.set('arr', this.arr.join(','));
		q.set('aller', this.go);
		if (this.withBack) q.set('retour', this.back);
		if (!this.rideAuto) q.set('trajet', String(this.ride));
		if (this.filters.days !== '1-5') q.set('jours', this.filters.days);
		if (this.filters.min > 1) q.set('min', String(this.filters.min));
		if (this.filters.type === 'electric') q.set('type', 'electrique');
		if (this.filters.period !== '12m') q.set('periode', this.filters.period === 'all' ? 'tout' : this.filters.period);
		return q;
	}

	/** Returns true if the query described a trip. */
	fromQuery(q: { get(k: string): string | null; has(k: string): boolean }): boolean {
		const ids = (v: string | null) => (v ?? '').split(',').filter((x) => /^\d{1,6}$/.test(x)).slice(0, 10);
		if (!q.has('dep') && !q.has('arr')) return false;
		this.dep = ids(q.get('dep'));
		this.arr = ids(q.get('arr'));
		const range = /^\d\d:\d\d-\d\d:\d\d$/;
		if (range.test(q.get('aller') ?? '')) this.go = q.get('aller')!;
		this.withBack = q.has('retour');
		if (range.test(q.get('retour') ?? '')) this.back = q.get('retour')!;
		const ride = Number(q.get('trajet'));
		this.rideAuto = !(ride >= 1 && ride <= 120);
		if (!this.rideAuto) this.ride = ride;
		this.filters = {
			days: ['1-5', '6-7', 'all'].includes(q.get('jours') ?? '') ? q.get('jours')! : '1-5',
			min: Math.min(Math.max(Number(q.get('min')) || 1, 1), 5),
			type: q.get('type') === 'electrique' ? 'electric' : 'any',
			period: parsePeriod(q.get('periode'))
		};
		return true;
	}

	save() {
		try {
			localStorage.setItem(STORAGE_KEY, this.toQuery().toString());
		} catch {
			/* private mode: ignore */
		}
	}

	load(): boolean {
		try {
			const v = localStorage.getItem(STORAGE_KEY);
			return v ? this.fromQuery(new URLSearchParams(v)) : false;
		} catch {
			return false;
		}
	}

	swap() {
		[this.dep, this.arr] = [this.arr, this.dep];
	}
}

function parsePeriod(v: string | null): Period {
	if (v === 'tout') return 'all';
	return PERIODS.some((p) => p.value === v && v !== 'all') ? (v as Period) : '12m';
}

export const trip = new Trip();

/** Stations, loaded once and refreshed when stale. */
class Stations {
	list = $state<Station[]>([]);
	updatedAt = $state<string>('');
	error = $state<string>('');
	byId = $derived(new Map(this.list.map((s) => [s.id, s])));
	private loadedAt = 0;

	async load(force = false) {
		if (!force && this.list.length && Date.now() - this.loadedAt < 60_000) return;
		try {
			const data = await fetchStations();
			this.list = data.stations;
			this.updatedAt = data.updated_at;
			this.loadedAt = Date.now();
			this.error = '';
		} catch (e) {
			this.error = (e as Error).message;
		}
	}

	name(id: string): string {
		return this.byId.get(id)?.name ?? `Station ${id}`;
	}
}

export const stations = new Stations();
