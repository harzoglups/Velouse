<script lang="ts">
	import { untrack } from 'svelte';
	import { fetchPlaces, type Place, type Station } from '#lib/api.ts';
	import { event as trackEvent } from '#lib/track.ts';
	import { distance, formatDistance, matches, words } from '#lib/text.ts';

	interface Props {
		label: string;
		hint: string;
		tone: 'dep' | 'arr';
		selected: string[];
		stations: Station[];
		active?: boolean; // map clicks go to this picker
		onactivate?: () => void;
		// called when something is chosen, to centre a map on it (place = searched place)
		onlocate?: (points: { lon: number; lat: number }[], place?: Place) => void;
	}
	let { label, hint, tone, selected = $bindable(), stations, active = false, onactivate, onlocate }: Props = $props();

	const NEARBY_RADIUS = 600; // metres: backup stations proposed around a chosen place or station

	let query = $state('');
	let open = $state(false);
	let highlighted = $state(0);
	let places = $state<Place[]>([]);
	let loading = $state(false);
	// Station or place chosen last: the stations around it are offered as backups.
	type Around = {
		name: string;
		lat: number;
		lon: number;
		place?: Place; // set when the anchor is a searched place (map marker)
		stationId?: string; // station the suggestions belong to (the anchor, or the one added for a place)
		candidates: { s: Station; d: number }[]; // every other station, closest first
	};
	let around = $state<Around | null>(null);
	const inputId = $derived(`picker-${tone}`);

	const indexed = $derived(stations.map((s) => ({ s, w: words(`${s.name} ${s.address} ${s.id}`) })));
	const stationHits = $derived.by(() => {
		const q = words(query);
		if (!q.length) return [];
		return indexed
			.filter(({ s, w }) => !selected.includes(s.id) && matches(w, q))
			.slice(0, 5)
			.map(({ s }) => s);
	});
	const byId = $derived(new Map(stations.map((s) => [s.id, s])));

	$effect(() => {
		const q = query.trim();
		if (q.length < 2) {
			places = [];
			return;
		}
		const ctrl = new AbortController();
		loading = true;
		const t = setTimeout(() => {
			fetchPlaces(q, ctrl.signal)
				.then((p) => (places = p))
				.catch(() => {})
				.finally(() => (loading = false));
		}, 150);
		return () => {
			clearTimeout(t);
			ctrl.abort();
		};
	});

	type Item = { type: 'station'; station: Station } | { type: 'place'; place: Place };
	const items = $derived<Item[]>([
		...stationHits.map((station) => ({ type: 'station' as const, station })),
		...places.map((place) => ({ type: 'place' as const, place }))
	]);

	function add(id: string) {
		if (!selected.includes(id) && selected.length < 10) selected = [...selected, id];
	}
	function remove(id: string) {
		selected = selected.filter((x) => x !== id);
	}
	function nearest(p: { lat: number; lon: number }) {
		return stations
			.map((s) => ({ s, d: distance(p.lat, p.lon, s.lat, s.lon) }))
			.sort((a, b) => a.d - b.d);
	}
	// Backup stations around an anchor (the stations of `list` other than the chosen one).
	function suggest(
		anchor: { name: string; lat: number; lon: number },
		list: { s: Station; d: number }[],
		stationId: string | undefined,
		place?: Place
	) {
		around = { name: anchor.name, lat: anchor.lat, lon: anchor.lon, place, stationId, candidates: list };
	}
	// When stations are removed (cross, map click, swap…), suggestions follow the
	// last remaining station; with none left they disappear.
	let previousCount = selected.length;
	$effect(() => {
		const sel = selected;
		untrack(() => {
			if (!sel.length) around = null;
			else if (sel.length < previousCount || (around?.stationId && !sel.includes(around.stationId)))
				suggestAround(sel[sel.length - 1]);
			previousCount = sel.length;
		});
	});

	/** Offer the stations around a station chosen elsewhere (e.g. on the map). */
	export function suggestAround(id: string) {
		const st = byId.get(id);
		if (st) suggest(st, nearest(st).filter((x) => x.s.id !== id), id);
	}
	function pick(it: Item) {
		if (it.type === 'station') {
			add(it.station.id);
			onlocate?.([it.station]);
			suggestAround(it.station.id);
		} else {
			trackEvent('place', { category: it.place.category });
			const list = nearest(it.place);
			if (list.length) add(list[0].s.id); // the closest station is what the user means
			onlocate?.(list.length ? [it.place, list[0].s] : [it.place], it.place);
			suggest(it.place, list.slice(1), list[0]?.s.id, it.place);
		}
		query = '';
		open = false;
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			open = false;
			return;
		}
		if (!items.length) return;
		if (e.key === 'ArrowDown') highlighted = (highlighted + 1) % items.length;
		else if (e.key === 'ArrowUp') highlighted = (highlighted - 1 + items.length) % items.length;
		else if (e.key === 'Enter') pick(items[highlighted]);
		else return;
		e.preventDefault();
	}
	// Suggestions among the stations not selected yet: up to 4 within walking
	// distance, otherwise the 2 closest flagged as far. Recomputed as the
	// selection changes, so adding one brings the next.
	const free = $derived(around?.candidates.filter((x) => !selected.includes(x.s.id)) ?? []);
	const close = $derived(free.filter((x) => x.d <= NEARBY_RADIUS).slice(0, 4));
	const far = $derived(close.length === 0);
	// far only because the nearby stations are already selected
	const closeTaken = $derived(far && (around?.candidates.some((x) => x.d <= NEARBY_RADIUS) ?? false));
	const backups = $derived(far ? free.slice(0, 2) : close);
	const dot = $derived(tone === 'dep' ? 'bg-dep' : 'bg-arr');
	const ring = $derived(tone === 'dep' ? 'ring-dep' : 'ring-arr');
	const optionClass = (i: number) =>
		`flex w-full items-baseline justify-between gap-3 px-3 py-2 text-left ${i === highlighted ? 'bg-stone-100 dark:bg-stone-800' : ''}`;
</script>

<div class="relative">
	<div class="mb-1.5 flex items-center justify-between gap-2">
		<label for={inputId} class="flex items-center gap-2 text-sm font-semibold">
			<span class="size-2.5 rounded-full {dot}"></span>{label}
		</label>
		{#if onactivate}
			<button
				type="button"
				class="rounded-lg px-2 py-1 text-xs font-medium {active
					? `ring-2 ${ring} bg-white dark:bg-stone-900`
					: 'text-stone-500 hover:bg-stone-100 dark:hover:bg-stone-800'}"
				onclick={onactivate}
				aria-pressed={active}>{active ? 'Clic sur la carte ✓' : 'Choisir sur la carte'}</button
			>
		{/if}
	</div>

	{#if selected.length}
		<ul class="mb-2 flex flex-wrap gap-1.5">
			{#each selected as id (id)}
				<li
					class="flex items-center gap-1 rounded-full border border-stone-200 bg-stone-50 py-1 pr-1 pl-3 text-sm dark:border-stone-700 dark:bg-stone-800"
				>
					<button
						type="button"
						class="max-w-56 truncate text-left hover:underline"
						title="Voir sur la carte"
						aria-label="Voir {byId.get(id)?.name ?? id} sur la carte"
						onclick={() => {
							const s = byId.get(id);
							if (s) onlocate?.([s]);
							suggestAround(id);
						}}>{byId.get(id)?.name ?? `Station ${id}`}</button
					>
					<button
						type="button"
						class="grid size-6 place-items-center rounded-full text-stone-500 hover:bg-stone-200 dark:hover:bg-stone-700"
						onclick={() => remove(id)}
						aria-label="Retirer {byId.get(id)?.name ?? id}">×</button
					>
				</li>
			{/each}
		</ul>
	{/if}

	{#if around && backups.length}
		<div class="mb-2 rounded-xl bg-stone-50 p-2.5 text-xs dark:bg-stone-800/60">
			<p class="mb-1.5 text-stone-600 dark:text-stone-300">
				{#if far}
					{#if closeTaken}
						Les stations à moins de {NEARBY_RADIUS} m de <strong>{around.name}</strong> sont déjà choisies. Les suivantes :
					{:else}
						Aucune autre station à moins de {NEARBY_RADIUS} m de <strong>{around.name}</strong>. Les plus proches :
					{/if}
				{:else}
					Autres stations près de <strong>{around.name}</strong> (en secours) :
				{/if}
			</p>
			<div class="flex flex-wrap gap-1.5">
				{#each backups as { s, d } (s.id)}
					<button
						type="button"
						class="rounded-full border border-dashed border-stone-300 px-2.5 py-1 hover:border-solid hover:bg-white dark:border-stone-600 dark:hover:bg-stone-900"
						onclick={() => {
							add(s.id);
							onlocate?.(around ? [around, s] : [s], around?.place);
						}}>+ {s.name} <span class="text-stone-500">· {formatDistance(d)}</span></button
					>
				{/each}
			</div>
		</div>
	{/if}

	<div class="relative">
		<input
			id={inputId}
			class="input pr-9"
			type="search"
			autocomplete="off"
			placeholder={selected.length ? 'Ajouter une station de secours…' : hint}
			bind:value={query}
			oninput={() => {
				open = true;
				highlighted = 0;
			}}
			onfocus={() => (open = true)}
			onblur={() => setTimeout(() => (open = false), 150)}
			{onkeydown}
			role="combobox"
			aria-expanded={open && items.length > 0}
			aria-controls="{inputId}-list"
			aria-autocomplete="list"
		/>
		{#if loading}
			<span
				class="absolute top-1/2 right-3 size-4 -translate-y-1/2 animate-spin rounded-full border-2 border-stone-300 border-t-brand-600"
			></span>
		{/if}
	</div>

	{#if open && items.length}
		<div
			id="{inputId}-list"
			role="listbox"
			class="absolute z-20 mt-1 max-h-80 w-full overflow-auto rounded-xl border border-stone-200 bg-white py-1 shadow-lg dark:border-stone-700 dark:bg-stone-900"
		>
			{#if stationHits.length}
				<p class="px-3 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-stone-500 uppercase">Stations</p>
				{#each stationHits as s, i (s.id)}
					<button
						type="button"
						role="option"
						aria-selected={i === highlighted}
						class={optionClass(i)}
						onmousedown={(e) => e.preventDefault()}
						onclick={() => pick({ type: 'station', station: s })}
					>
						<span class="font-medium">{s.name}</span>
						<span class="shrink-0 text-xs text-stone-500">n° {s.id}</span>
					</button>
				{/each}
			{/if}
			{#if places.length}
				<p class="px-3 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-stone-500 uppercase">
					Lieux <span class="font-normal normal-case">· ajoute la station la plus proche</span>
				</p>
				{#each places as p, j (p.name + p.lat + p.lon)}
					{@const i = stationHits.length + j}
					<button
						type="button"
						role="option"
						aria-selected={i === highlighted}
						class={optionClass(i)}
						onmousedown={(e) => e.preventDefault()}
						onclick={() => pick({ type: 'place', place: p })}
					>
						<span class="font-medium">{p.name}</span>
						<span class="shrink-0 text-xs text-stone-500">{p.category}</span>
					</button>
				{/each}
			{/if}
		</div>
	{/if}
</div>
