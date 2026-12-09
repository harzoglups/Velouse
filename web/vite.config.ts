import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

// The site is a static SPA embedded in the Go binary (internal/webui/dist).
// In dev, API and map assets are proxied to a local `velouse serve` on :8080.
const backend = 'http://127.0.0.1:8080';
const devAdmin = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env
	.VELOUSE_DEV_ADMIN;

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			adapter: adapter({
				pages: '../internal/webui/dist',
				assets: '../internal/webui/dist',
				fallback: 'index.html',
				strict: false
			})
		})
	],
	server: {
		proxy: {
			'/api': backend,
			'/tiles': backend,
			'/healthz': backend,
			// dev only: VELOUSE_DEV_ADMIN=user:password authenticates /admin data calls
			'/admin/api': {
				target: backend,
				headers: devAdmin ? { Authorization: 'Basic ' + btoa(devAdmin) } : {}
			}
		}
	}
});
