import adapter from '@sveltejs/adapter-static';

const config = {
	kit: {
		adapter: adapter({
			pages: '../internal/ui/static',
			assets: '../internal/ui/static'
		})
	}
};

export default config;
