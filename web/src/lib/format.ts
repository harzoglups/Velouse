import type { Ratio } from './api';

/** "97 %" (French formatting), or "–" when undefined. */
export function pct(r: Ratio, digits = 0): string {
	if (r === null || r === undefined) return '–';
	return `${(r * 100).toLocaleString('fr-FR', { maximumFractionDigits: digits, minimumFractionDigits: digits })} %`;
}

/** Risk level of a success ratio: drives colours everywhere. */
export type Level = 'good' | 'fair' | 'poor' | 'bad' | 'none';

export function level(ok: Ratio): Level {
	if (ok === null || ok === undefined) return 'none';
	if (ok >= 0.98) return 'good';
	if (ok >= 0.93) return 'fair';
	if (ok >= 0.8) return 'poor';
	return 'bad';
}

/** "≈ 1 jour sur 12" for a success ratio, "presque jamais" when tiny. */
export function oneIn(ok: Ratio): string {
	if (ok === null || ok === undefined) return 'pas de données';
	const risk = 1 - ok;
	if (risk < 0.005) return 'presque jamais';
	if (risk >= 0.5) return `${pct(risk)} du temps`;
	return `≈ 1 fois sur ${Math.round(1 / risk)}`;
}

export const WEEKDAYS = ['Lun', 'Mar', 'Mer', 'Jeu', 'Ven', 'Sam', 'Dim'];

export function plural(n: number, one: string, many: string): string {
	return `${n.toLocaleString('fr-FR')} ${n > 1 ? many : one}`;
}
