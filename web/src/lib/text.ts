/** Normalises text for search: lower case, no accents, words only. */
export function words(s: string): string[] {
	return s
		.normalize('NFD')
		.replace(/[̀-ͯ]/g, '')
		.toLowerCase()
		.split(/[^a-z0-9]+/)
		.filter(Boolean);
}

/** True if every query word starts a word of the text. */
export function matches(textWords: string[], queryWords: string[]): boolean {
	return queryWords.every((q) => textWords.some((w) => w.startsWith(q)));
}

/** Distance in metres between two WGS84 points (equirectangular, fine at city scale). */
export function distance(lat1: number, lon1: number, lat2: number, lon2: number): number {
	const r = 6371000;
	const x = ((lon2 - lon1) * Math.PI) / 180 * Math.cos((((lat1 + lat2) / 2) * Math.PI) / 180);
	const y = ((lat2 - lat1) * Math.PI) / 180;
	return r * Math.hypot(x, y);
}

/** "350 m", "1,2 km" */
export function formatDistance(m: number): string {
	return m < 1000 ? `${Math.round(m / 10) * 10} m` : `${(m / 1000).toLocaleString('fr-FR', { maximumFractionDigits: 1 })} km`;
}

const LOWER_WORDS = new Set(['de', 'du', 'des', 'la', 'le', 'les', 'l', 'd', 'et', 'au', 'aux', 'à', 'en', 'sur', 'sous']);

// acronyms stay in upper case (keep in sync with seo.go)
const ACRONYMS = new Set([
	'urss', 'cnes', 'onera', 'inp', 'laas', 'cgb', 'sncf', 'cnrs', 'chu', 'insa', 'enac', 'isae', 'iut', 'ups',
	'enseeiht', 'ensiacet', 'ensat', 'mjc', 'edf', 'zi', 'za', 'zac', 'rd', 'rn'
]);

/** "RUE DU POIDS DE L'HUILE" → "Rue du Poids de l'Huile" (same rule as TitleCase in seo.go). */
export function titleCase(s: string): string {
	let first = true;
	return s.replace(/[\p{L}\p{N}]+/gu, (w) => {
		const low = w.toLowerCase();
		if (ACRONYMS.has(low)) {
			first = false;
			return low.toUpperCase();
		}
		const keep = !first && LOWER_WORDS.has(low);
		first = false;
		return keep ? low : low.charAt(0).toUpperCase() + low.slice(1);
	});
}
