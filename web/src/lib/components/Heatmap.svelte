<script lang="ts">
	import type { HeatmapResult } from '#lib/api.ts';
	import { level, pct, WEEKDAYS } from '#lib/format.ts';

	let { data }: { data: HeatmapResult } = $props();
	const hours = Array.from({ length: 24 }, (_, h) => h);
</script>

<div class="overflow-x-auto">
	<table class="w-full min-w-[34rem] table-fixed border-separate border-spacing-0.5 text-[11px]">
		<thead>
			<tr>
				<th class="w-9"></th>
				{#each hours as h (h)}
					<th class="font-normal text-stone-500">{h % 3 === 0 ? `${h}h` : ''}</th>
				{/each}
			</tr>
		</thead>
		<tbody>
			{#each data.rows as row (row.weekday)}
				<tr>
					<th class="pr-1 text-left font-medium text-stone-500">{WEEKDAYS[row.weekday - 1]}</th>
					{#each row.values as v, h (h)}
						<td class="lvl-{level(v)} h-6 rounded-sm" title="{WEEKDAYS[row.weekday - 1]} {h}h : {pct(v)}"></td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
</div>
