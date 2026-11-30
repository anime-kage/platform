import adapter from '@sveltejs/adapter-node';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/** @type {import('@sveltejs/kit').Config} */
const config = {
	// Consult https://svelte.dev/docs/kit/integrations
	// for more information about preprocessors
	preprocess: vitePreprocess(),

	kit: {
		// adapter-auto only supports some environments, see https://svelte.dev/docs/kit/adapter-auto for a list.
		// If your environment is not supported, or you settled on a specific environment, switch out the adapter.
		// See https://svelte.dev/docs/kit/adapters for more information about adapters.
		adapter: adapter(),
		alias: {
			'$shared': '../shared'
		},
		// Open tabs ask once a minute whether a new build has shipped; when one
		// has, the next click loads the page fresh instead of navigating inside the
		// old code. Without it a tab kept running whatever it first loaded: after
		// the 19 Sep dead-login fix, tabs opened days earlier were still sending a
		// dead login every minute, because nothing ever told them to reload.
		version: {
			pollInterval: 60_000
		}
	}
};

export default config;
