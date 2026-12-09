<script lang="ts">
	import { onMount } from 'svelte';
	import { stations } from '#lib/state.svelte.ts';
	import { isExcluded, setExcluded } from '#lib/track.ts';
	import LineChart from '#lib/components/admin/LineChart.svelte';
	import BarList from '#lib/components/admin/BarList.svelte';
	import HourBars from '#lib/components/admin/HourBars.svelte';

	type KeyCount = { key: string; n: number };
	interface Stats {
		from: string;
		to: string;
		prev_from: string;
		prev_to: string;
		series: { day: string; metrics: Record<string, number> | null }[];
		totals: Record<string, number>;
		prev_totals: Record<string, number>;
		tops: Record<string, KeyCount[]>;
		api: { endpoint: string; calls: number; errors: number; p50_ms: string; p95_ms: string; cache_hit: number }[];
		system: Record<string, any>;
	}

	let days = $state(30);
	let data = $state<Stats | null>(null);
	let error = $state('');
	let excluded = $state(false);

	onMount(() => {
		stations.load();
		excluded = isExcluded();
	});

	$effect(() => {
		const d = days;
		error = '';
		fetch(`/admin/api/stats?days=${d}`, { credentials: 'same-origin' })
			.then((r) => (r.ok ? r.json() : Promise.reject(new Error(`HTTP ${r.status}`))))
			.then((s: Stats) => (data = s))
			.catch((e) => (error = (e as Error).message));
	});

	const kpis = [
		{ key: 'visitors', label: 'Visiteurs uniques', hint: 'somme des visiteurs uniques de chaque jour' },
		{ key: 'visit', label: 'Visites' },
		{ key: 'pageview', label: 'Pages vues' },
		{ key: 'trip', label: 'Trajets calculés' },
		{ key: 'station', label: 'Pages station vues' },
		{ key: 'place', label: 'Lieux recherchés' },
		{ key: 'map', label: 'Cartes ouvertes (trajet)' }
	];

	const fmt = (n: number | undefined) => (n ?? 0).toLocaleString('fr-FR');
	function delta(cur = 0, prev = 0): { text: string; tone: string } {
		if (!prev) return cur ? { text: 'nouveau', tone: 'text-stone-500' } : { text: '–', tone: 'text-stone-500' };
		const d = (cur - prev) / prev;
		const text = `${d >= 0 ? '+' : ''}${Math.round(d * 100)} %`;
		return { text, tone: d >= 0 ? 'text-emerald-700 dark:text-emerald-400' : 'text-red-700 dark:text-red-400' };
	}
	const seriesOf = (m: string) => data?.series.map((d) => d.metrics?.[m] ?? 0) ?? [];
	const dayList = $derived(data?.series.map((d) => d.day) ?? []);
	const top = (m: string) => data?.tops[m] ?? [];
	const sys = $derived(data?.system ?? {});
	const c = $derived(sys.collector ?? {});

	const stationName = (id: string) => stations.byId.get(id)?.name ?? `Station ${id}`;
	const pairName = (k: string) => {
		const [dep, arr] = k.split(' → ');
		const names = (ids: string) => ids.split(',').map(stationName).join(' / ');
		return `${names(dep)} → ${names(arr)}`;
	};
	const optionLabels: Record<string, string> = {
		'period:all': 'Période : tout l’historique',
		'period:12m': 'Période : 12 mois',
		'period:6m': 'Période : 6 mois',
		'period:3m': 'Période : 3 mois',
		'period:1m': 'Période : 1 mois',
		'period:1w': 'Période : 1 semaine',
		'days:1-5': 'Jours : lun–ven',
		'days:6-7': 'Jours : week-end',
		'days:all': 'Jours : tous',
		'type:any': 'Vélo : tous types',
		'type:electric': 'Vélo : électrique',
		'ride:auto': 'Durée : estimée',
		'ride:manual': 'Durée : réglée à la main',
		'back:yes': 'Avec retour',
		'back:no': 'Aller seul'
	};
	const optionLabel = (k: string) => optionLabels[k] ?? (k.startsWith('min:') ? `Au moins ${k.slice(4)} vélo(s)` : k);
	const pageLabel = (k: string) =>
		({ '/': 'Mon trajet', '/carte': 'Carte', '/station': 'Pages station', '/a-propos': 'À propos' })[k] ?? k;

	const bytes = (n: number | undefined) => {
		if (!n) return '0';
		const u = ['o', 'Ko', 'Mo', 'Go', 'To'];
		const i = Math.min(u.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
		return `${(n / 1024 ** i).toLocaleString('fr-FR', { maximumFractionDigits: 1 })} ${u[i]}`;
	};
	const ago = (iso: string | undefined) => {
		if (!iso || iso.startsWith('0001')) return 'jamais';
		const s = Math.round((Date.now() - new Date(iso).getTime()) / 1000);
		if (s < 120) return `il y a ${s} s`;
		if (s < 7200) return `il y a ${Math.round(s / 60)} min`;
		if (s < 172800) return `il y a ${Math.round(s / 3600)} h`;
		return `il y a ${Math.round(s / 86400)} j`;
	};
	const date = (iso: string | undefined) =>
		iso ? new Date(iso).toLocaleDateString('fr-FR', { day: 'numeric', month: 'long', year: 'numeric' }) : '–';

	function toggleExcluded() {
		excluded = !excluded;
		setExcluded(excluded);
	}
</script>

<svelte:head>
	<title>Statistiques — Velouse</title>
	<meta name="robots" content="noindex" />
</svelte:head>

<div class="admin space-y-5">
	<header class="flex flex-wrap items-end justify-between gap-3">
		<div>
			<h1 class="text-2xl font-bold tracking-tight">Statistiques du site</h1>
			<p class="text-sm text-stone-500">
				Mesure anonyme : aucun cookie, aucune adresse IP conservée, uniquement des compteurs par jour.
			</p>
		</div>
		<div class="flex items-center gap-2">
			<label for="days" class="text-sm text-stone-500">Période</label>
			<select id="days" class="input w-auto py-1.5 text-sm" bind:value={days}>
				<option value={7}>7 jours</option>
				<option value={30}>30 jours</option>
				<option value={90}>90 jours</option>
				<option value={365}>365 jours</option>
			</select>
		</div>
	</header>

	{#if error}
		<p class="rounded-xl bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-200">Erreur : {error}</p>
	{/if}

	{#if data}
		<p class="text-xs text-stone-500">
			Du {date(data.from)} au {date(data.to)}, comparé aux {days} jours précédents ({date(data.prev_from)} – {date(data.prev_to)}).
		</p>

		<section class="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-7">
			{#each kpis as k (k.key)}
				{@const d = delta(data.totals[k.key], data.prev_totals[k.key])}
				<div class="card !p-3" title={k.hint ?? ''}>
					<div class="text-xs text-stone-500">{k.label}</div>
					<div class="text-2xl font-semibold tabular-nums">{fmt(data.totals[k.key])}</div>
					<div class="text-xs {d.tone}">{d.text} <span class="text-stone-500">vs {fmt(data.prev_totals[k.key])}</span></div>
				</div>
			{/each}
		</section>

		<section class="card">
			<h2 class="mb-3 font-semibold">Fréquentation par jour</h2>
			<LineChart
				days={dayList}
				series={[
					{ name: 'Visiteurs uniques', color: 'var(--c-visitors)', values: seriesOf('visitors') },
					{ name: 'Pages vues', color: 'var(--c-views)', values: seriesOf('pageview') }
				]}
			/>
		</section>

		<div class="grid gap-5 lg:grid-cols-2">
			<section class="card">
				<h2 class="mb-3 font-semibold">Trajets calculés par jour</h2>
				<LineChart days={dayList} series={[{ name: 'Trajets calculés', color: 'var(--c-visitors)', values: seriesOf('trip') }]} height={160} />
			</section>
			<section class="card">
				<h2 class="mb-3 font-semibold">Pages vues par heure</h2>
				<HourBars items={top('hour')} />
			</section>
		</div>

		<div class="grid gap-5 md:grid-cols-2 lg:grid-cols-3">
			<section class="card"><h2 class="mb-3 font-semibold">Pages</h2><BarList items={top('pageview')} label={pageLabel} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Origine des visites</h2><BarList items={top('referrer')} label={(k) => (k === 'direct' ? 'Accès direct / inconnu' : k)} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Appareils</h2><BarList items={top('device')} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Navigateurs</h2><BarList items={top('browser')} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Systèmes</h2><BarList items={top('os')} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Largeur d’écran</h2><BarList items={top('screen')} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Application installée</h2><BarList items={top('standalone')} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Lieux recherchés (catégorie)</h2><BarList items={top('place')} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Options des calculs</h2><BarList items={top('option')} label={optionLabel} limit={10} /></section>
		</div>

		<div class="grid gap-5 lg:grid-cols-2">
			<section class="card"><h2 class="mb-3 font-semibold">Trajets les plus calculés</h2><BarList items={top('trip_pair')} label={pairName} limit={10} /></section>
			<section class="card"><h2 class="mb-3 font-semibold">Stations les plus consultées</h2><BarList items={top('station')} label={stationName} limit={10} /></section>
		</div>

		<section class="card overflow-x-auto">
			<h2 class="mb-3 font-semibold">API</h2>
			{#if data.api.length}
				<table class="w-full text-sm">
					<thead class="text-left text-xs text-stone-500">
						<tr><th class="py-1 pr-3">Endpoint</th><th class="pr-3 text-right">Appels</th><th class="pr-3 text-right">Erreurs</th><th class="pr-3 text-right">Médiane</th><th class="pr-3 text-right">95 %</th><th class="text-right">Cache</th></tr>
					</thead>
					<tbody class="tabular-nums">
						{#each data.api as a (a.endpoint)}
							<tr class="border-t border-stone-100 dark:border-stone-800">
								<td class="py-1.5 pr-3 font-mono text-xs">{a.endpoint}</td>
								<td class="pr-3 text-right">{fmt(a.calls)}</td>
								<td class="pr-3 text-right {a.errors ? 'text-red-700 dark:text-red-400' : ''}">{fmt(a.errors)}</td>
								<td class="pr-3 text-right">{a.p50_ms} ms</td>
								<td class="pr-3 text-right">{a.p95_ms} ms</td>
								<td class="text-right">{a.cache_hit < 0 ? '–' : `${Math.round(a.cache_hit * 100)} %`}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{:else}
				<p class="text-sm text-stone-500">Pas encore de données.</p>
			{/if}
		</section>

		<section class="card">
			<h2 class="mb-3 font-semibold">Données et serveur</h2>
			<dl class="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-2 lg:grid-cols-3">
				<div><dt class="text-xs text-stone-500">Dernier relevé</dt><dd>{ago(c.last_success)}</dd></div>
				<div><dt class="text-xs text-stone-500">Relevés réussis (24 h)</dt><dd class="tabular-nums">{fmt(c.ok_24h)} / {fmt(c.runs_24h)}</dd></div>
				<div><dt class="text-xs text-stone-500">Collecte depuis</dt><dd>{date(c.since)}</dd></div>
				<div><dt class="text-xs text-stone-500">Stations</dt><dd class="tabular-nums">{fmt(c.stations)}</dd></div>
				<div>
					<dt class="text-xs text-stone-500">Historique analysé</dt>
					<dd>{date(sys.data_first_day)} → {date(sys.data_last_day)}</dd>
					<dd class="text-xs text-stone-500">Journées complètes ; la journée en cours est ajoutée la nuit suivante (4 h).</dd>
				</div>
				<div><dt class="text-xs text-stone-500">Matrice des durées</dt><dd>{sys.ride_matrix ? `${ago(sys.ride_matrix.generated)} (${fmt(sys.ride_matrix.stations)} stations)` : 'absente'}</dd></div>
				<div><dt class="text-xs text-stone-500">Lieux indexés</dt><dd class="tabular-nums">{fmt(sys.places)}</dd></div>
				<div><dt class="text-xs text-stone-500">Base / archive brute</dt><dd>{bytes((sys.sizes?.['velouse.db'] ?? 0) + (sys.sizes?.['velouse.db-wal'] ?? 0))} / {bytes(sys.sizes?.raw)}</dd></div>
				<div><dt class="text-xs text-stone-500">Tuiles / OSRM / sauvegardes</dt><dd>{bytes(sys.sizes?.tiles)} / {bytes(sys.sizes?.osrm)} / {bytes(sys.sizes?.backups)}</dd></div>
				<div><dt class="text-xs text-stone-500">Statistiques d’audience</dt><dd>{bytes(sys.sizes?.['analytics.db'])}</dd></div>
				<div><dt class="text-xs text-stone-500">Disque libre</dt><dd>{bytes(sys.disk_free)} sur {bytes(sys.disk_total)}</dd></div>
				<div><dt class="text-xs text-stone-500">Version</dt><dd class="font-mono text-xs">{sys.version}</dd></div>
			</dl>
		</section>
	{:else if !error}
		<div class="h-96 animate-pulse rounded-2xl bg-stone-100 dark:bg-stone-800"></div>
	{/if}

	<section class="card text-sm">
		<label class="flex items-center gap-2 font-medium">
			<input type="checkbox" class="size-4 accent-brand-600" checked={excluded} onchange={toggleExcluded} />
			Ne pas compter mes visites depuis ce navigateur
		</label>
		<p class="mt-1 text-xs text-stone-500">Réglage mémorisé dans ce navigateur uniquement.</p>
	</section>
</div>

<style>
	.admin {
		--c-visitors: #0d9488;
		--c-views: #2563eb;
		--c-primary: #0d9488;
	}
	@media (prefers-color-scheme: dark) {
		.admin {
			--c-views: #3b82f6;
		}
	}
</style>
