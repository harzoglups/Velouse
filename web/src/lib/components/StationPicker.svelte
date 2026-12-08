<script lang="ts">
	import type { Station } from '#lib/api.ts';

	interface Props {
		label: string;
		hint: string;
		tone: 'dep' | 'arr';
		selected: string[];
		stations: Station[];
		active?: boolean; // map clicks go to this picker
		onactivate?: () => void;
	}
	let { label, hint, tone, selected = $bindable(), stations, active = false, onactivate }: Props = $props();

	let query = $state('');
	let open = $state(false);
	let highlighted = $state(0);
	const inputId = $derived(`picker-${tone}`);

	const norm = (s: string) =>
		s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();

	const indexed = $derived(stations.map((s) => ({ s, key: norm(`${s.name} ${s.address} ${s.id}`) })));
	const suggestions = $derived.by(() => {
		const words = norm(query).split(' ').filter(Boolean);
		if (!words.length) return [];
		return indexed
			.filter(({ s, key }) => !selected.includes(s.id) && words.every((w) => key.includes(w)))
			.slice(0, 8)
			.map(({ s }) => s);
	});
	const byId = $derived(new Map(stations.map((s) => [s.id, s])));

	function add(id: string) {
		if (!selected.includes(id) && selected.length < 10) selected = [...selected, id];
		query = '';
		open = false;
	}
	function remove(id: string) {
		selected = selected.filter((x) => x !== id);
	}
	function onkeydown(e: KeyboardEvent) {
		if (!suggestions.length) return;
		if (e.key === 'ArrowDown') highlighted = (highlighted + 1) % suggestions.length;
		else if (e.key === 'ArrowUp') highlighted = (highlighted - 1 + suggestions.length) % suggestions.length;
		else if (e.key === 'Enter') add(suggestions[highlighted].id);
		else if (e.key === 'Escape') open = false;
		else return;
		e.preventDefault();
	}
	const dot = $derived(tone === 'dep' ? 'bg-dep' : 'bg-arr');
	const ring = $derived(tone === 'dep' ? 'ring-dep' : 'ring-arr');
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
					<span class="max-w-56 truncate">{byId.get(id)?.name ?? `Station ${id}`}</span>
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

	<input
		id={inputId}
		class="input"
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
		aria-expanded={open && suggestions.length > 0}
		aria-controls="{inputId}-list"
		aria-autocomplete="list"
	/>
	{#if open && suggestions.length}
		<ul
			id="{inputId}-list"
			role="listbox"
			class="absolute z-20 mt-1 max-h-72 w-full overflow-auto rounded-xl border border-stone-200 bg-white py-1 shadow-lg dark:border-stone-700 dark:bg-stone-900"
		>
			{#each suggestions as s, i (s.id)}
				<li role="option" aria-selected={i === highlighted}>
					<button
						type="button"
						class="flex w-full items-baseline justify-between gap-3 px-3 py-2 text-left {i === highlighted
							? 'bg-stone-100 dark:bg-stone-800'
							: ''}"
						onmousedown={(e) => e.preventDefault()}
						onclick={() => add(s.id)}
					>
						<span class="font-medium">{s.name}</span>
						<span class="shrink-0 text-xs text-stone-500">n° {s.id}</span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>
