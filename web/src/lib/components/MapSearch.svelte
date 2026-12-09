<script lang="ts">
	import { fetchPlaces, type Place, type Station } from '#lib/api.ts';
	import { event as trackEvent } from '#lib/track.ts';
	import { matches, words } from '#lib/text.ts';

	export type Pick = { type: 'station'; station: Station } | { type: 'place'; place: Place };

	interface Props {
		stations: Station[];
		onpick: (p: Pick) => void;
		placeholder?: string;
	}
	let { stations, onpick, placeholder = 'Rechercher une station, une gare, une rue…' }: Props = $props();

	let query = $state('');
	let open = $state(false);
	let highlighted = $state(0);
	let places = $state<Place[]>([]);
	let loading = $state(false);

	const indexed = $derived(stations.map((s) => ({ s, w: words(`${s.name} ${s.id}`) })));
	const stationHits = $derived.by(() => {
		const q = words(query);
		if (!q.length) return [];
		return indexed
			.filter(({ w }) => matches(w, q))
			.slice(0, 5)
			.map(({ s }) => s);
	});

	// Places come from the server, fetched as the user types (debounced).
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

	const items = $derived<Pick[]>([
		...stationHits.map((station) => ({ type: 'station' as const, station })),
		...places.map((place) => ({ type: 'place' as const, place }))
	]);

	function pick(p: Pick) {
		if (p.type === 'place') trackEvent('place', { category: p.place.category });
		onpick(p);
		query = p.type === 'station' ? p.station.name : p.place.name;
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
</script>

<div class="relative">
	<input
		class="input pr-9 shadow-md"
		type="search"
		autocomplete="off"
		{placeholder}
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
		aria-controls="map-search-list"
		aria-autocomplete="list"
		aria-label="Rechercher une station ou un lieu"
	/>
	{#if loading}
		<span class="absolute top-1/2 right-3 size-4 -translate-y-1/2 animate-spin rounded-full border-2 border-stone-300 border-t-brand-600"></span>
	{/if}

	{#if open && query.trim() && (items.length || !loading)}
		<div
			id="map-search-list"
			role="listbox"
			class="absolute z-30 mt-1 max-h-[60dvh] w-full overflow-auto rounded-xl border border-stone-200 bg-white py-1 shadow-xl dark:border-stone-700 dark:bg-stone-900"
		>
			{#if stationHits.length}
				<p class="px-3 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-stone-500 uppercase">Stations</p>
				{#each stationHits as s, i (s.id)}
					<button
						type="button"
						role="option"
						aria-selected={i === highlighted}
						class="flex w-full items-baseline justify-between gap-3 px-3 py-2 text-left {i === highlighted ? 'bg-stone-100 dark:bg-stone-800' : ''}"
						onmousedown={(e) => e.preventDefault()}
						onclick={() => pick({ type: 'station', station: s })}
					>
						<span class="font-medium">{s.name}</span>
						<span class="shrink-0 text-xs text-stone-500">
							{s.live ? `${s.live.mech + s.live.elec} vélos · ${s.live.docks} places` : `n° ${s.id}`}
						</span>
					</button>
				{/each}
			{/if}
			{#if places.length}
				<p class="px-3 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-stone-500 uppercase">Lieux</p>
				{#each places as p, j (p.name + p.lat + p.lon)}
					{@const i = stationHits.length + j}
					<button
						type="button"
						role="option"
						aria-selected={i === highlighted}
						class="flex w-full items-baseline justify-between gap-3 px-3 py-2 text-left {i === highlighted ? 'bg-stone-100 dark:bg-stone-800' : ''}"
						onmousedown={(e) => e.preventDefault()}
						onclick={() => pick({ type: 'place', place: p })}
					>
						<span class="font-medium">{p.name}</span>
						<span class="shrink-0 text-xs text-stone-500">{p.category}</span>
					</button>
				{/each}
			{/if}
			{#if !items.length && !loading}
				<p class="px-3 py-2 text-sm text-stone-500">Aucun résultat.</p>
			{/if}
		</div>
	{/if}
</div>
