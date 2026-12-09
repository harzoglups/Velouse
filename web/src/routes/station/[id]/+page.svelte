<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { afterNavigate, goto } from '$app/navigation';
	import {
		fetchHeatmap,
		fetchMonthly,
		FEW_DAYS,
		PERIODS,
		type HeatmapResult,
		type MonthlyResult,
		type Filters
	} from '#lib/api.ts';
	import { level, pct, plural } from '#lib/format.ts';
	import { titleCase } from '#lib/text.ts';
	import { stations, trip } from '#lib/state.svelte.ts';
	import Heatmap from '#lib/components/Heatmap.svelte';
	import { event as trackEvent } from '#lib/track.ts';
	import TimeRange from '#lib/components/TimeRange.svelte';

	const id = $derived(page.params.id ?? '');
	const station = $derived(stations.byId.get(id));
	// list loaded and the id is not in it
	const unknown = $derived(stations.list.length > 0 && !station);
	const known = $derived(!!station); // boolean: does not re-run effects when the list refreshes

	let mode = $state<'bikes' | 'docks'>('bikes');
	let range = $state('07:00-09:00');
	let filters = $state<Filters>({ days: '1-5', min: 1, type: 'any', period: '12m' });
	let heat = $state<HeatmapResult | null>(null);
	let monthly = $state<MonthlyResult | null>(null);
	let error = $state('');

	onMount(() => stations.load());

	// Back link: a true history step when coming from the trip or the map (the
	// page comes back as it was left), the trip planner otherwise. Matters in
	// the installed app, which has no browser back button.
	let from = $state<string | null>(null);
	afterNavigate(({ from: f }) => {
		const p = f?.url.pathname;
		if (p === '/' || p === '/carte') from = p;
		else if (!p) from = null; // direct arrival (search engine, shared link)
	});
	const backLabel = $derived(from === '/' ? 'Mon trajet' : from === '/carte' ? 'Carte' : 'Calculer un trajet');
	function back(e: MouseEvent) {
		if (from) {
			e.preventDefault();
			history.back();
		}
	}

	$effect(() => {
		if (id && known) trackEvent('station', { id });
	});

	$effect(() => {
		const sid = id;
		const m = mode;
		const f = { ...filters };
		const r = range;
		error = '';
		if (unknown) return;
		Promise.all([fetchHeatmap(sid, m, f), fetchMonthly(sid, m, r, f)])
			.then(([h, mo]) => {
				heat = h;
				monthly = mo;
			})
			.catch((e) => (error = (e as Error).message));
	});

	function useIn(role: 'dep' | 'arr') {
		const list = role === 'dep' ? trip.dep : trip.arr;
		if (!list.includes(id)) {
			if (role === 'dep') trip.dep = [...trip.dep, id];
			else trip.arr = [...trip.arr, id];
		}
		trip.save();
		goto('/?' + trip.toQuery().toString());
	}
	const what = $derived(mode === 'bikes' ? 'au moins un vélo' : 'au moins une place libre');
</script>

<svelte:head>
	<title
		>{station
			? `${titleCase(station.name)} : vélos et places VélôToulouse`
			: unknown
				? 'Station introuvable'
				: `Station ${id}`} — Velouse</title
	>
</svelte:head>

{#if unknown}
	<section class="card max-w-xl space-y-3">
		<h1 class="text-2xl font-bold tracking-tight">Station introuvable</h1>
		<p class="text-sm text-stone-600 dark:text-stone-400">
			Aucune station VélôToulouse ne porte le numéro {id}. Elle a peut-être été supprimée, ou le lien est erroné.
		</p>
		<p class="flex gap-4 text-sm font-medium">
			<a class="text-brand-700 underline dark:text-brand-100" href="/carte">Voir la carte des stations</a>
			<a class="text-brand-700 underline dark:text-brand-100" href="/">Calculer un trajet</a>
		</p>
	</section>
{:else}
<div class="space-y-5">
	<a
		href={from ?? '/'}
		onclick={back}
		class="-my-2 inline-flex items-center gap-1 rounded-lg py-2 pr-2 text-sm font-medium text-brand-700 hover:underline dark:text-brand-100"
		>← {backLabel}</a
	>
	<section class="card">
		<p class="text-xs text-stone-500">Station n° {id}</p>
		<h1 class="text-2xl font-bold tracking-tight">{station?.name ?? '…'}</h1>
		{#if station}
			<p class="text-sm text-stone-500">{station.address} · {station.capacity} bornes</p>
			{#if station.live}
				<div class="mt-4 grid grid-cols-3 gap-2 text-center">
					<div class="rounded-xl bg-stone-50 p-3 dark:bg-stone-800/60">
						<div class="text-2xl font-semibold">{station.live.mech}</div>
						<div class="text-xs text-stone-500">mécaniques</div>
					</div>
					<div class="rounded-xl bg-stone-50 p-3 dark:bg-stone-800/60">
						<div class="text-2xl font-semibold">{station.live.elec}</div>
						<div class="text-xs text-stone-500">électriques</div>
					</div>
					<div class="rounded-xl bg-stone-50 p-3 dark:bg-stone-800/60">
						<div class="text-2xl font-semibold">{station.live.docks}</div>
						<div class="text-xs text-stone-500">places libres</div>
					</div>
				</div>
				<p class="mt-2 text-xs text-stone-500">
					En ce moment{station.live.disabled ? ` · ${plural(station.live.disabled, 'vélo hors service', 'vélos hors service')}` : ''}{!station.live.renting
						? ' · station fermée'
						: ''}
				</p>
			{/if}
			<div class="mt-4 flex flex-wrap gap-2">
				<button type="button" class="btn btn-primary" onclick={() => useIn('dep')}>Partir d’ici</button>
				<button type="button" class="btn btn-ghost border border-stone-200 dark:border-stone-700" onclick={() => useIn('arr')}
					>Arriver ici</button
				>
			</div>
		{/if}
	</section>

	<section class="card space-y-4">
		<div class="flex flex-wrap items-center gap-2">
			<div class="inline-flex rounded-xl bg-stone-100 p-1 dark:bg-stone-800" role="group" aria-label="Mesure">
				{#each [['bikes', 'Trouver un vélo'], ['docks', 'Trouver une place']] as [v, l] (v)}
					<button
						type="button"
						class="rounded-lg px-3 py-1.5 text-sm font-medium {mode === v ? 'bg-white shadow-sm dark:bg-stone-900' : 'text-stone-500'}"
						onclick={() => (mode = v as 'bikes' | 'docks')}
						aria-pressed={mode === v}>{l}</button
					>
				{/each}
			</div>
			<select class="input w-auto py-1.5 text-sm" bind:value={filters.period} aria-label="Période">
				{#each PERIODS as p (p.value)}
					<option value={p.value}>{p.label}</option>
				{/each}
			</select>
		</div>

		<div>
			<h2 class="font-semibold">Probabilité de trouver {what}, par jour et heure</h2>
			{#if heat}
				<p class="mb-3 text-xs text-stone-500">{plural(heat.meta.days_used, 'jour', 'jours')} analysés.</p>
				{#if heat.meta.days_used < FEW_DAYS}
					<p class="mb-3 rounded-xl bg-amber-50 p-2.5 text-xs text-amber-900 dark:bg-amber-950 dark:text-amber-100">
						Peu de données sur cette période : chaque case ne repose que sur un ou deux jours.
					</p>
				{/if}
				<Heatmap data={heat} />
				<div class="mt-2 flex flex-wrap gap-3 text-[11px] text-stone-500">
					<span class="flex items-center gap-1"><i class="lvl-good size-3 rounded-sm"></i>≥ 98 %</span>
					<span class="flex items-center gap-1"><i class="lvl-fair size-3 rounded-sm"></i>93–98 %</span>
					<span class="flex items-center gap-1"><i class="lvl-poor size-3 rounded-sm"></i>80–93 %</span>
					<span class="flex items-center gap-1"><i class="lvl-bad size-3 rounded-sm"></i>&lt; 80 %</span>
				</div>
			{:else if !error}
				<div class="h-48 animate-pulse rounded-xl bg-stone-100 dark:bg-stone-800"></div>
			{/if}
		</div>
	</section>

	<section class="card space-y-4">
		<h2 class="font-semibold">Évolution mois par mois (jours ouvrés)</h2>
		<div class="max-w-sm"><TimeRange label="Créneau" id="monthly" bind:value={range} /></div>
		{#if monthly}
			{#if monthly.months.length}
				<div class="flex h-40 items-end gap-1 overflow-x-auto pb-6">
					{#each monthly.months as m (m.month)}
						<div class="flex h-full min-w-5 flex-1 flex-col items-center justify-end gap-1" title="{m.month} : {pct(m.ok)}">
							<div class="lvl-{level(m.ok)} w-full rounded-t" style="height: {(m.ok ?? 0) * 100}%"></div>
							<span class="-mb-6 h-4 text-[10px] whitespace-nowrap text-stone-500">{['01', '04', '07', '10'].includes(m.month.slice(5)) ? m.month.slice(2).replace('-', '/') : ''}</span>
						</div>
					{/each}
				</div>
			{:else}
				<p class="text-sm text-stone-500">Pas de données sur ce créneau.</p>
			{/if}
		{/if}
	</section>
	{#if error}<p class="text-sm text-red-600">{error}</p>{/if}
</div>
{/if}
