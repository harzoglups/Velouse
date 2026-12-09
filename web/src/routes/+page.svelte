<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { fetchRide, fetchTrip, PERIODS, type Place, type RideEstimate, type TripResult as Result } from '#lib/api.ts';
	import { trip, stations } from '#lib/state.svelte.ts';
	import StationPicker from '#lib/components/StationPicker.svelte';
	import { event as trackEvent } from '#lib/track.ts';
	import TimeRange from '#lib/components/TimeRange.svelte';
	import TripResult from '#lib/components/TripResult.svelte';
	import { pct } from '#lib/format.ts';

	let mounted = $state(false);
	let showMap = $state(false);
	let target = $state<'dep' | 'arr'>('dep');
	let StationMap: typeof import('#lib/components/StationMap.svelte').default | undefined = $state();
	let map: { show(points: { lon: number; lat: number }[]): void } | undefined = $state();
	let marker = $state<Place | null>(null);
	let depPicker: { suggestAround(id: string): void } | undefined = $state();
	let arrPicker: { suggestAround(id: string): void } | undefined = $state();
	// One map instance, placed under the pickers on small screens, in the
	// results column on large ones.
	let wide = $state(false);

	let goRes = $state<Result | null>(null);
	let backRes = $state<Result | null>(null);
	let loading = $state(false);
	let error = $state('');
	let seq = 0;

	// Restore the trip before the first render (URL first, then local memory):
	// rendering the empty state first would make the layout jump.
	if (!trip.fromQuery(page.url.searchParams)) trip.load();

	// Small screens: a returning visitor (trip restored) sees a summary and the
	// results; the form opens on demand. Large screens always show both.
	let collapsed = $state(trip.ready);
	// back from a station page: reopen the page as it was left (form open or not)
	export const snapshot = {
		capture: () => collapsed,
		restore: (v: boolean) => (collapsed = v)
	};
	// Small screens: the results follow the form; a floating button leads to
	// them while they are out of view.
	let resultsEl: HTMLElement | undefined = $state();
	let resultsInView = $state(false);
	$effect(() => {
		if (!resultsEl) return;
		const io = new IntersectionObserver(([e]) => (resultsInView = e.isIntersecting));
		io.observe(resultsEl);
		return () => io.disconnect();
	});
	const showJump = $derived(trip.ready && !collapsed && !resultsInView);
	function jumpToResults() {
		resultsEl?.scrollIntoView({ behavior: 'smooth', block: 'start' });
	}
	function edit() {
		collapsed = false;
		scrollTo({ top: 0 });
	}
	// mean share of trips without trouble over the slots, as in TripResult
	function average(r: Result | null): number | null {
		const v = (r?.slots ?? []).map((s) => s.trip_ok).filter((x): x is number => x !== null);
		return v.length ? v.reduce((a, b) => a + b, 0) / v.length : null;
	}
	const jumpLabel = $derived.by(() => {
		const a = average(goRes);
		if (a === null) return '';
		const b = trip.withBack ? average(backRes) : null;
		return b === null ? `aller ${pct(a)}` : `aller ${pct(a)} · retour ${pct(b)}`;
	});

	onMount(() => {
		stations.load();
		mounted = true;
		const mq = matchMedia('(min-width: 1024px)');
		wide = mq.matches;
		const onchange = () => (wide = mq.matches);
		mq.addEventListener('change', onchange);
		return () => mq.removeEventListener('change', onchange);
	});

	// number of 15-min slots in a "HH:MM-HH:MM" range
	const rows = (range: string) => {
		const [a, b] = range.split('-').map((t) => +t.slice(0, 2) * 60 + +t.slice(3));
		return Math.max(1, Math.ceil((b - a) / 15));
	};

	async function openMap(t: 'dep' | 'arr') {
		target = t;
		if (!showMap) trackEvent('map', { page: '/' });
		showMap = true;
		StationMap ??= (await import('#lib/components/StationMap.svelte')).default;
	}

	// Something was chosen in a picker: show it on the map.
	async function locate(t: 'dep' | 'arr', points: { lon: number; lat: number }[], place?: Place) {
		marker = place ?? null;
		await openMap(t);
		await tick();
		map?.show(points);
	}

	function pick(id: string) {
		const list = target === 'dep' ? trip.dep : trip.arr;
		const other = target === 'dep' ? trip.arr : trip.dep;
		if (other.includes(id)) return;
		const adding = !list.includes(id);
		const next = adding ? [...list, id].slice(0, 10) : list.filter((x) => x !== id);
		if (target === 'dep') trip.dep = next;
		else trip.arr = next;
		if (adding) (target === 'dep' ? depPicker : arrPicker)?.suggestAround(id);
	}

	function example() {
		trip.dep = ['61', '93']; // Gare Matabiau
		trip.arr = ['10', '6']; // Esquirol, Capitole
		trip.go = '07:30-09:30';
		trip.back = '17:00-19:30';
		trip.withBack = true;
		trip.rideAuto = true;
	}

	// Automatic ride time: real bike routes when available (server side),
	// otherwise a straight-line estimate. The trip is computed once it is known.
	let rideInfo = $state<RideEstimate | null>(null);
	let rideKey = $state(''); // stations the current estimate is for
	$effect(() => {
		if (!mounted || !trip.ready || !trip.rideAuto) return;
		const dep = [...trip.dep];
		const arr = [...trip.arr];
		const key = dep.join(',') + '>' + arr.join(',');
		if (key === rideKey) return;
		fetchRide(dep, arr)
			.then((r) => {
				if (!trip.rideAuto) return;
				trip.ride = r.minutes;
				rideInfo = r;
			})
			.catch(() => (rideInfo = null))
			.finally(() => (rideKey = key));
	});
	const rideReady = $derived(!trip.rideAuto || rideKey === trip.dep.join(',') + '>' + trip.arr.join(','));

	// Keep URL + storage in sync and (re)load results, debounced.
	$effect(() => {
		if (!mounted) return;
		const query = trip.toQuery().toString();
		replaceState(`?${query}`, {});
		trip.save();
		if (!trip.ready) {
			goRes = backRes = null;
			return;
		}
		if (!rideReady) return; // wait for the ride estimate: avoids computing twice
		const dep = [...trip.dep];
		const arr = [...trip.arr];
		const { go, back, withBack, ride } = trip;
		const filters = { ...trip.filters };
		const id = ++seq;
		loading = true;
		const timer = setTimeout(async () => {
			try {
				const [a, r] = await Promise.all([
					fetchTrip(dep, arr, go, ride, filters),
					withBack ? fetchTrip(arr, dep, back, ride, filters) : Promise.resolve(null)
				]);
				if (id !== seq) return;
				goRes = a;
				backRes = r;
				error = '';
				trackEvent('trip', {
					dep: dep.join(','),
					arr: arr.join(','),
					period: filters.period,
					days: filters.days,
					type: filters.type,
					min: String(filters.min),
					ride: trip.rideAuto ? 'auto' : 'manual',
					back: withBack ? 'yes' : 'no'
				});
			} catch (e) {
				if (id === seq) error = `Impossible de calculer : ${(e as Error).message}`;
			} finally {
				if (id === seq) loading = false;
			}
		}, 250);
		return () => clearTimeout(timer);
	});

	const names = (ids: string[]) => ids.map((id) => stations.name(id)).join(' ou ');
	const dayLabel = $derived(
		({ '1-5': 'jours ouvrés', '6-7': 'week-ends', all: 'tous les jours' } as Record<string, string>)[trip.filters.days] ?? 'jours choisis'
	);
	// current options, shown on the folded "Options" line; non-default ones stand out
	const optionTags = $derived([
		{ text: trip.filters.min > 1 ? `au moins ${trip.filters.min} vélos` : '1 vélo suffit', changed: trip.filters.min > 1 },
		{ text: trip.filters.type === 'electric' ? 'électrique' : 'tout vélo', changed: trip.filters.type === 'electric' },
		{ text: PERIODS.find((p) => p.value === trip.filters.period)?.label ?? '', changed: trip.filters.period !== '12m' }
	]);
	const periodLabel = $derived(PERIODS.find((p) => p.value === trip.filters.period)?.short ?? '');
</script>

<svelte:head><title>Velouse — vais-je trouver un VélôToulouse et une place ?</title></svelte:head>

{#if !trip.ready}
	<section class="mb-6">
		<h1 class="text-2xl font-bold tracking-tight sm:text-3xl">Vais-je trouver un vélo… et une place ?</h1>
		<p class="mt-2 max-w-2xl text-stone-600 dark:text-stone-400">
			Choisissez vos stations de départ et d’arrivée (plusieurs si vous acceptez de marcher un peu) : Velouse
			calcule, à partir de l’historique, la probabilité que votre trajet se passe sans souci, créneau par
			créneau.
		</p>
		<button type="button" class="btn btn-ghost mt-3 -ml-2 text-brand-700 dark:text-brand-100" onclick={example}>
			Voir un exemple : Gare Matabiau → Capitole
		</button>
		<p class="mt-1 text-sm text-stone-600 dark:text-stone-400">
			Ou explorez une station : heures creuses, heures pleines, jour par jour →
			<a class="font-medium text-brand-700 underline dark:text-brand-100" href="/carte">carte des stations</a>
		</p>
	</section>
{/if}

{#if collapsed && trip.ready}
	<section class="card mb-5 flex items-start gap-3 lg:hidden" aria-label="Mon trajet">
		<div class="min-w-0 flex-1 text-sm">
			<p class="font-semibold">{names(trip.dep)} → {names(trip.arr)}</p>
			<p class="text-stone-500">
				<span class="whitespace-nowrap">aller {trip.go.replace('-', '–')}</span>
				{#if trip.withBack}· <span class="whitespace-nowrap">retour {trip.back.replace('-', '–')}</span>{/if}
				· <span class="whitespace-nowrap">{dayLabel}</span>
			</p>
		</div>
		<button type="button" class="btn btn-ghost shrink-0 border border-stone-200 py-1.5 dark:border-stone-700" onclick={edit}
			>Modifier</button
		>
	</section>
{/if}

<div class="grid gap-5 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] {showJump ? 'max-lg:pb-20' : ''}">
	<form class="space-y-5 {collapsed && trip.ready ? 'max-lg:hidden' : ''}" onsubmit={(e) => e.preventDefault()}>
		<div class="card space-y-4">
			<StationPicker
				bind:this={depPicker}
				label="Départ"
				hint="Station, gare, rue, lieu… (ex. gare Matabiau)"
				tone="dep"
				bind:selected={trip.dep}
				stations={stations.list}
				active={showMap && target === 'dep'}
				onactivate={() => openMap('dep')}
				onlocate={(points, place) => locate('dep', points, place)}
			/>
			<div class="flex justify-center">
				<button
					type="button"
					class="btn btn-ghost py-1 text-xs"
					onclick={() => trip.swap()}
					disabled={!trip.dep.length && !trip.arr.length}>⇅ Inverser</button
				>
			</div>
			<StationPicker
				bind:this={arrPicker}
				label="Arrivée"
				hint="Station, rue, lieu de travail…"
				tone="arr"
				bind:selected={trip.arr}
				stations={stations.list}
				active={showMap && target === 'arr'}
				onactivate={() => openMap('arr')}
				onlocate={(points, place) => locate('arr', points, place)}
			/>
			{#if stations.error}<p class="text-sm text-red-600">Stations indisponibles : {stations.error}</p>{/if}
		</div>

		{#if showMap && StationMap && !wide}
			<StationMap bind:this={map} stations={stations.list} dep={trip.dep} arr={trip.arr} {marker} onpick={pick} class="h-72" />
		{/if}

		<div class="card space-y-4">
			<div>
				<span class="label">Jours de la semaine</span>
				<div class="flex flex-wrap gap-1.5">
					{#each [['1-5', 'Lun–Ven'], ['6-7', 'Week-end'], ['all', 'Tous']] as [v, l] (v)}
						<button
							type="button"
							class="btn py-1.5 {trip.filters.days === v ? 'btn-primary' : 'btn-ghost border border-stone-200 dark:border-stone-700'}"
							aria-pressed={trip.filters.days === v}
							onclick={() => (trip.filters.days = v)}>{l}</button
						>
					{/each}
				</div>
			</div>
			<TimeRange label="Aller : je pars entre" id="go" bind:value={trip.go} />
			<label class="flex items-center gap-2 text-sm font-medium">
				<input type="checkbox" class="size-4 accent-brand-600" bind:checked={trip.withBack} />
				Calculer aussi le retour
			</label>
			{#if trip.withBack}
				<TimeRange label="Retour : je repars entre" id="back" bind:value={trip.back} />
			{/if}
			<div>
				<label class="label" for="ride">Durée du trajet à vélo : {trip.ride} min</label>
				<input
					id="ride"
					type="range"
					min="2"
					max="60"
					step="1"
					class="w-full accent-brand-600"
					bind:value={trip.ride}
					oninput={() => (trip.rideAuto = false)}
				/>
				<p class="mt-1 text-xs text-stone-500">
					{#if trip.rideAuto}
						{#if !trip.ready}
							Estimée automatiquement dès que départ et arrivée sont choisis.
						{:else if rideInfo?.source === 'routes'}
							Itinéraire vélo calculé entre vos stations (pistes cyclables, sens uniques), + 1 min pour prendre
							et rendre le vélo{trip.dep.length + trip.arr.length > 2 ? ' ; moyenne entre les stations choisies' : ''}. Ajustez si besoin.
						{:else if rideInfo}
							Estimation approximative : {rideInfo.distance_km?.toLocaleString('fr-FR')} km (distance à vol d’oiseau × 1,3 pour
							les détours) à 15 km/h. L’itinéraire réel n’est pas disponible pour ces stations. Ajustez si besoin.
						{/if}
					{:else}
						Réglée à la main ·
						<button
							type="button"
							class="text-brand-700 underline dark:text-brand-100"
							onclick={() => {
								trip.rideAuto = true;
								rideKey = '';
							}}>revenir à l’estimation</button
						>
					{/if}
				</p>
			</div>
		</div>

		<details class="card group">
			<summary class="cursor-pointer list-none text-sm font-semibold">
				<span class="flex items-center gap-2">
					Options
					<span class="flex min-w-0 flex-1 flex-wrap gap-1 font-normal group-open:hidden">
						{#each optionTags as t (t.text)}
							<span
								class="rounded-full px-2 py-0.5 text-xs {t.changed
									? 'bg-brand-50 font-medium text-brand-700 dark:bg-brand-700/20 dark:text-brand-100'
									: 'bg-stone-100 text-stone-600 dark:bg-stone-800 dark:text-stone-300'}">{t.text}</span
							>
						{/each}
					</span>
					<span class="ml-auto text-stone-400 group-open:rotate-180">⌄</span>
				</span>
			</summary>
			<div class="mt-4 space-y-4">
				<div>
					<span class="label">Vélos nécessaires au départ</span>
					<div class="flex flex-wrap gap-1.5">
						{#each [1, 2, 3] as n (n)}
							<button
								type="button"
								class="btn py-1.5 {trip.filters.min === n ? 'btn-primary' : 'btn-ghost border border-stone-200 dark:border-stone-700'}"
								onclick={() => (trip.filters.min = n)}>{n === 1 ? 'Au moins 1' : `Au moins ${n}`}</button
							>
						{/each}
					</div>
					<p class="mt-1 text-xs text-stone-500">Un vélo resté seul est souvent en panne : « au moins 2 » est plus prudent.</p>
				</div>
				<label class="flex items-center gap-2 text-sm font-medium">
					<input
						type="checkbox"
						class="size-4 accent-brand-600"
						checked={trip.filters.type === 'electric'}
						onchange={(e) => (trip.filters.type = e.currentTarget.checked ? 'electric' : 'any')}
					/>
					Vélo électrique uniquement
				</label>
				<div>
					<label class="label" for="period">Période analysée</label>
					<select id="period" class="input" bind:value={trip.filters.period}>
						{#each PERIODS as p (p.value)}
							<option value={p.value}>{p.label}</option>
						{/each}
					</select>
					<p class="mt-1 text-xs text-stone-500">Plus la période est courte, plus elle reflète la situation récente… et moins le résultat est fiable.</p>
				</div>
			</div>
		</details>
	</form>

	<div class="scroll-mt-20 space-y-5" bind:this={resultsEl}>
		{#if showMap && StationMap && wide}
			<StationMap bind:this={map} stations={stations.list} dep={trip.dep} arr={trip.arr} {marker} onpick={pick} class="h-96" />
		{/if}

		{#if trip.ready}
			<TripResult
				title="Aller · départ {trip.go.replace('-', ' – ')}"
				subtitle="{names(trip.dep)} → {names(trip.arr)} · {dayLabel}, {periodLabel}"
				result={goRes}
				expectedRows={rows(trip.go)}
				ride={trip.ride}
				{loading}
				{error}
			/>
			{#if trip.withBack}
				<TripResult
					title="Retour · départ {trip.back.replace('-', ' – ')}"
					subtitle="{names(trip.arr)} → {names(trip.dep)} · {dayLabel}, {periodLabel}"
					result={backRes}
					expectedRows={rows(trip.back)}
					ride={trip.ride}
					{loading}
					{error}
				/>
			{/if}
			<section class="card" aria-labelledby="stations-detail">
				<h2 id="stations-detail" class="text-lg font-semibold">Vos stations en détail</h2>
				<p class="mb-3 text-sm text-stone-500">Toute la semaine heure par heure, et l’évolution mois par mois.</p>
				<ul class="divide-y divide-stone-100 dark:divide-stone-800">
					{#each [...trip.dep.map((id) => ({ id, tone: 'dep' })), ...trip.arr.map((id) => ({ id, tone: 'arr' }))] as st (st.tone + st.id)}
						<li>
							<a
								href="/station/{st.id}"
								class="-mx-2 flex items-center gap-3 rounded-xl px-2 py-2.5 hover:bg-stone-50 dark:hover:bg-stone-800/60"
							>
								<span class="size-2.5 shrink-0 rounded-full {st.tone === 'dep' ? 'bg-dep' : 'bg-arr'}" aria-hidden="true"></span>
								<span class="min-w-0 flex-1 truncate text-sm font-medium">{stations.name(st.id)}</span>
								<span class="shrink-0 text-xs text-stone-500">{st.tone === 'dep' ? 'départ' : 'arrivée'}</span>
								<span class="shrink-0 text-sm text-brand-700 dark:text-brand-100">Statistiques →</span>
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{:else}
			<div class="card grid min-h-48 place-items-center text-center text-sm text-stone-500">
				<p>Choisissez au moins une station de départ et une station d’arrivée.</p>
			</div>
		{/if}
	</div>
</div>

{#if showJump}
	<button
		type="button"
		class="btn btn-primary fixed inset-x-4 z-40 justify-between rounded-full py-3 shadow-lg lg:hidden"
		style="bottom: calc(env(safe-area-inset-bottom) + 1rem)"
		onclick={jumpToResults}
	>
		<span>Voir le résultat</span>
		<span class="tabular-nums">{loading && !jumpLabel ? 'calcul…' : jumpLabel} ↓</span>
	</button>
{/if}
