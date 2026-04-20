import adapter from '@sveltejs/adapter-static';

const config = {
	kit: {
		adapter: adapter({
			pages: '../internal/ui/static',
			assets: '../internal/ui/static',
			fallback: '200.html'
		})
	}
};

export default config;
