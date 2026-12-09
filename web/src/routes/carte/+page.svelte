<script lang="ts">
	import { onMount } from 'svelte';
	import { stations } from '#lib/state.svelte.ts';
	import StationMap from '#lib/components/StationMap.svelte';
	import MapSearch, { type Pick } from '#lib/components/MapSearch.svelte';
	import type { Place, Station } from '#lib/api.ts';
	import { distance, formatDistance } from '#lib/text.ts';

	let map: ReturnType<typeof StationMap> | undefined = $state();
	let selected = $state<Station | undefined>();
	let place = $state<Place | null>(null);

	onMount(() => {
		stations.load(true);
		const t = setInterval(() => stations.load(true), 60_000);
		return () => clearInterval(t);
	});

	// Stations closest to the searched place.
	const nearby = $derived.by(() => {
		if (!place) return [];
		const p = place;
		return stations.list
			.map((s) => ({ s, d: distance(p.lat, p.lon, s.lat, s.lon) }))
			.sort((a, b) => a.d - b.d)
			.slice(0, 5);
	});

	function onsearch(p: Pick) {
		if (p.type === 'station') {
			place = null;
			selected = p.station;
			map?.flyTo(p.station.lon, p.station.lat, 16);
		} else {
			selected = undefined;
			place = p.place;
			map?.flyTo(p.place.lon, p.place.lat, 15.5);
		}
	}

	function choose(s: Station) {
		selected = s;
		map?.flyTo(s.lon, s.lat, 16);
	}

	const bikes = (s: Station) => (s.live ? s.live.mech + s.live.elec : null);
</script>

<svelte:head><title>Carte des stations VélôToulouse — Velouse</title></svelte:head>

<div class="relative -mx-4 -my-5 sm:mx-0 sm:my-0">
	<StationMap
		bind:this={map}
		stations={stations.list}
		dep={selected ? [selected.id] : []}
		marker={place}
		onpick={(id) => (selected = stations.byId.get(id))}
		class="h-[calc(100dvh-3.5rem)] rounded-none border-0 sm:h-[75dvh] sm:rounded-2xl sm:border"
	/>

	<div class="absolute top-3 right-14 left-3 z-20 sm:right-auto sm:w-96">
		<MapSearch stations={stations.list} onpick={onsearch} />
	</div>

	{#if selected}
		{@const live = selected.live}
		<div class="card absolute inset-x-3 bottom-3 z-10 sm:right-auto sm:left-3 sm:w-80">
			<div class="flex items-start justify-between gap-2">
				<div>
					<h2 class="font-semibold">{selected.name}</h2>
					<p class="text-xs text-stone-500">n° {selected.id} · {selected.capacity} bornes</p>
				</div>
				<button type="button" class="btn btn-ghost -mt-1 -mr-2 px-2 py-1" onclick={() => (selected = undefined)} aria-label="Fermer"
					>×</button
				>
			</div>
			{#if live}
				<p class="mt-2 text-sm">
					<strong>{live.mech + live.elec}</strong> vélos ({live.elec} électriques) · <strong>{live.docks}</strong> places
					{#if !live.renting}<span class="text-red-600"> · fermée</span>{/if}
				</p>
			{/if}
			<div class="mt-3 flex gap-2">
				{#if place}
					<button type="button" class="btn btn-ghost border border-stone-200 dark:border-stone-700" onclick={() => (selected = undefined)}
						>← Retour</button
					>
				{/if}
				<a class="btn btn-primary flex-1" href="/station/{selected.id}">Statistiques de la station</a>
			</div>
		</div>
	{:else if place}
		<div class="card absolute inset-x-3 bottom-3 z-10 sm:right-auto sm:left-3 sm:w-96">
			<div class="flex items-start justify-between gap-2">
				<div>
					<p class="text-xs text-stone-500">{place.category}</p>
					<h2 class="font-semibold">Stations près de {place.name}</h2>
				</div>
				<button type="button" class="btn btn-ghost -mt-1 -mr-2 px-2 py-1" onclick={() => (place = null)} aria-label="Fermer">×</button>
			</div>
			<ul class="mt-2 divide-y divide-stone-100 dark:divide-stone-800">
				{#each nearby as { s, d } (s.id)}
					<li>
						<button
							type="button"
							class="flex w-full items-center justify-between gap-3 py-2 text-left hover:bg-stone-50 dark:hover:bg-stone-800/60"
							onclick={() => choose(s)}
						>
							<span class="min-w-0">
								<span class="block truncate text-sm font-medium">{s.name}</span>
								<span class="text-xs text-stone-500">
									{formatDistance(d)} · {bikes(s) === null ? 'état inconnu' : `${bikes(s)} vélos, ${s.live?.docks} places`}
								</span>
							</span>
							<span class="text-stone-400">›</span>
						</button>
					</li>
				{/each}
			</ul>
		</div>
	{/if}
</div>
