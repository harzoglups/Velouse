<script lang="ts">
	import { FEW_DAYS, type TripResult, type Ratio } from '#lib/api.ts';
	import { level, oneIn, pct, plural } from '#lib/format.ts';
	import { stations } from '#lib/state.svelte.ts';

	interface Props {
		title: string;
		subtitle: string;
		result: TripResult | null;
		loading: boolean;
		error: string;
		expectedRows?: number; // skeleton height while loading (avoids layout shift)
		ride?: number; // minutes: arrival figures are for departure + ride
		slot?: number; // slot length in minutes
	}
	let { title, subtitle, result, loading, error, expectedRows = 8, ride = 0, slot = 15 }: Props = $props();

	// "07:15" + 20 → "07:35"
	function shift(hhmm: string, minutes: number): string {
		const t = (+hhmm.slice(0, 2) * 60 + +hhmm.slice(3) + minutes) % 1440;
		return `${String(Math.floor(t / 60)).padStart(2, '0')}:${String(t % 60).padStart(2, '0')}`;
	}
	const span = (start: string, offset: number) => `${shift(start, offset)}–${shift(start, offset + slot)}`;

	let expanded = $state<string | null>(null);

	const usable = $derived(result?.slots.filter((s) => s.trip_ok !== null) ?? []);
	const best = $derived(
		usable.reduce<(typeof usable)[number] | null>((b, s) => (!b || s.trip_ok! > b.trip_ok! ? s : b), null)
	);
	const worst = $derived(
		usable.reduce<(typeof usable)[number] | null>((w, s) => (!w || s.trip_ok! < w.trip_ok! ? s : w), null)
	);
	const average = $derived(usable.length ? usable.reduce((a, s) => a + s.trip_ok!, 0) / usable.length : null);
	const coarse = $derived((result?.meta.resolution_s ?? []).some((r) => r > 120));

	function cause(bike: Ratio, dock: Ratio): string {
		if (bike === null || dock === null) return '';
		const b = 1 - bike;
		const d = 1 - dock;
		if (b < 0.005 && d < 0.005) return '';
		return b >= d ? 'surtout faute de vélo au départ' : 'surtout faute de place à l’arrivée';
	}
</script>

<section class="card">
	<header class="mb-4">
		<h2 class="text-lg font-semibold">{title}</h2>
		<p class="text-sm text-stone-500">{subtitle}</p>
	</header>

	{#if error}
		<p class="rounded-xl bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-200">{error}</p>
	{:else if !result}
		<div aria-busy={loading} aria-label="Calcul en cours">
			<div class="mb-4 h-[5.5rem] animate-pulse rounded-xl bg-stone-100 dark:bg-stone-800"></div>
			<div class="space-y-1.5">
				{#each Array(expectedRows) as _, i (i)}<div class="h-10 animate-pulse rounded-xl bg-stone-100 dark:bg-stone-800"></div>{/each}
			</div>
		</div>
	{:else if result && !usable.length}
		<p class="text-sm text-stone-500">Pas encore assez de données pour ces stations et ce créneau.</p>
	{:else if result}
		<div class="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-3">
			<div class="rounded-xl bg-stone-50 p-3 dark:bg-stone-800/60">
				<div class="text-xs text-stone-500">Sur la plage</div>
				<div class="text-xl font-semibold tabular-nums">{pct(average)}</div>
				<div class="text-xs text-stone-500">de trajets sans souci</div>
			</div>
			{#if best}
				<div class="rounded-xl bg-stone-50 p-3 dark:bg-stone-800/60">
					<div class="text-xs text-stone-500">Meilleur départ</div>
					<div class="text-xl font-semibold tabular-nums">{best.start}</div>
					<div class="text-xs text-stone-500">souci {oneIn(best.trip_ok)}</div>
				</div>
			{/if}
			{#if worst && worst !== best}
				<div class="col-span-2 rounded-xl bg-stone-50 p-3 sm:col-span-1 dark:bg-stone-800/60">
					<div class="text-xs text-stone-500">Pire départ</div>
					<div class="text-xl font-semibold tabular-nums">{worst.start}</div>
					<div class="text-xs text-stone-500">souci {oneIn(worst.trip_ok)}</div>
				</div>
			{/if}
		</div>

		<ol class="space-y-1.5" class:opacity-60={loading}>
			{#each result.slots as s (s.start)}
				{@const lvl = level(s.trip_ok)}
				<li>
					<button
						type="button"
						class="flex w-full items-center gap-3 rounded-xl px-2 py-1.5 text-left hover:bg-stone-50 dark:hover:bg-stone-800/60"
						onclick={() => (expanded = expanded === s.start ? null : s.start)}
						aria-expanded={expanded === s.start}
					>
						<span class="w-12 shrink-0 text-sm font-medium tabular-nums">{s.start}</span>
						<span class="relative h-7 flex-1 overflow-hidden rounded-lg bg-stone-100 dark:bg-stone-800">
							<span
								class="lvl-{lvl} absolute inset-y-0 left-0 rounded-lg"
								style="width: {Math.max((s.trip_ok ?? 0) * 100, 2)}%"
							></span>
							<span class="absolute inset-0 flex items-center px-2 text-xs font-semibold tabular-nums mix-blend-normal">
								<span class="rounded bg-white/80 px-1 text-stone-900 dark:bg-stone-900/80 dark:text-stone-100"
									>{pct(s.trip_ok)}</span
								>
							</span>
						</span>
						<span class="hidden w-40 shrink-0 text-xs text-stone-500 sm:block">souci {oneIn(s.trip_ok)}</span>
					</button>
					{#if expanded === s.start}
						<div class="mx-2 mt-1 mb-2 rounded-xl bg-stone-50 p-3 text-sm dark:bg-stone-800/60">
							<p class="mb-2 text-stone-600 dark:text-stone-300">
								Départ {span(s.start, 0)} : souci {oneIn(s.trip_ok)}{cause(s.bike_ok, s.dock_ok)
									? `, ${cause(s.bike_ok, s.dock_ok)}`
									: ''}.
							</p>
							<div class="grid gap-3 sm:grid-cols-2">
								<div>
									<div class="mb-1 text-xs font-semibold text-dep">
										Vélo au départ, {span(s.start, 0)} : {pct(s.bike_ok, 1)}
									</div>
									<ul class="space-y-0.5 text-xs">
										{#each Object.entries(s.dep_stations) as [id, r] (id)}
											<li class="flex justify-between gap-2">
												<a class="truncate underline decoration-stone-300 underline-offset-2 hover:text-brand-700 dark:decoration-stone-600 dark:hover:text-brand-100" href="/station/{id}">{stations.name(id)}</a><span class="tabular-nums">{pct(r, 1)}</span>
											</li>
										{/each}
									</ul>
								</div>
								<div>
									<div class="mb-1 text-xs font-semibold text-arr">
										Place à l’arrivée, vers {span(s.start, ride)} : {pct(s.dock_ok, 1)}
										<span class="block font-normal text-stone-500">(départ + {ride} min)</span>
									</div>
									<ul class="space-y-0.5 text-xs">
										{#each Object.entries(s.arr_stations) as [id, r] (id)}
											<li class="flex justify-between gap-2">
												<a class="truncate underline decoration-stone-300 underline-offset-2 hover:text-brand-700 dark:decoration-stone-600 dark:hover:text-brand-100" href="/station/{id}">{stations.name(id)}</a><span class="tabular-nums">{pct(r, 1)}</span>
											</li>
										{/each}
									</ul>
								</div>
							</div>
						</div>
					{/if}
				</li>
			{/each}
		</ol>

		{#if result.meta.days_used < FEW_DAYS}
			<p class="mt-4 rounded-xl bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-100">
				Peu de données : seulement {plural(result.meta.days_used, 'jour analysé', 'jours analysés')}. Ces chiffres peuvent
				dépendre d’un événement ponctuel (grève, pluie, travaux) ; élargissez la période pour une tendance plus sûre.
			</p>
		{/if}

		<p class="mt-4 text-xs text-stone-500">
			Calculé sur {plural(result.meta.days_used, 'jour', 'jours')}, minute par minute.
			{#if coarse}
				Une partie de l’historique a été relevée toutes les 12 à 16 min : les vidages très brefs peuvent
				être sous-estimés.
			{/if}
			Touchez un créneau pour le détail par station ; touchez une station pour ses statistiques.
		</p>
	{/if}
</section>
