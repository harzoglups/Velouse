<script lang="ts">
	import { onMount } from 'svelte';
	import { stations } from '#lib/state.svelte.ts';
	import StationMap from '#lib/components/StationMap.svelte';
	import type { Station } from '#lib/api.ts';

	let selected = $state<Station | undefined>();
	onMount(() => {
		stations.load(true);
		const t = setInterval(() => stations.load(true), 60_000);
		return () => clearInterval(t);
	});
</script>

<svelte:head><title>Carte des stations — Velouse</title></svelte:head>

<div class="relative -mx-4 -my-5 sm:mx-0 sm:my-0">
	<StationMap
		stations={stations.list}
		dep={selected ? [selected.id] : []}
		onpick={(id) => (selected = stations.byId.get(id))}
		class="h-[calc(100dvh-3.5rem)] rounded-none border-0 sm:h-[75dvh] sm:rounded-2xl sm:border"
	/>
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
			<a class="btn btn-primary mt-3 w-full" href="/station/{selected.id}">Statistiques de la station</a>
		</div>
	{/if}
</div>
