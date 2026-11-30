import { describe, it, expect } from 'vitest';
import { downloadUrl, providerLabel, sourceName } from './providers';

describe('providerLabel', () => {
	it('maps known slugs to their real casing', () => {
		expect(providerLabel('vtbe')).toBe('VTBE');
		expect(providerLabel('mp4upload')).toBe('Mp4Upload');
		expect(providerLabel('doodstream')).toBe('DoodStream');
		expect(providerLabel('voe')).toBe('VOE');
		expect(providerLabel('calameo')).toBe('Calaméo');
	});

	it('treats aliases of one service as the same name', () => {
		// dood.li, doods.pro and d0000d.com are all DoodStream.
		expect(providerLabel('dood')).toBe(providerLabel('doodstream'));
	});

	it('normalises case and whitespace', () => {
		expect(providerLabel('  VTBE  ')).toBe('VTBE');
		expect(providerLabel('SibNet')).toBe('Sibnet');
	});

	it('title-cases a slug it has not been taught', () => {
		// An import script may know a provider before this file does; the
		// source button still has to render a name.
		expect(providerLabel('newhost')).toBe('Newhost');
	});

	it('returns empty string for an empty slug', () => {
		expect(providerLabel('')).toBe('');
		expect(providerLabel('   ')).toBe('');
	});
});

describe('sourceName', () => {
	it('prefers the provider column', () => {
		expect(sourceName({ provider: 'vtbe', hostingUrl: 'https://other.com/x' })).toBe('VTBE');
	});

	it('falls back to the host for rows stored before provider was written', () => {
		expect(sourceName({ hostingUrl: 'https://www.sibnet.ru/video123' })).toBe('Sibnet');
		expect(sourceName({ hostingUrl: 'https://mp4upload.com/x' })).toBe('Mp4Upload');
	});

	it('strips a www prefix before matching', () => {
		expect(sourceName({ hostingUrl: 'https://www.vtbe.to/e/abc' })).toBe('VTBE');
	});

	it('never renders a blank button', () => {
		expect(sourceName({}, 0)).toBe('Sursa 1');
		expect(sourceName({}, 2)).toBe('Sursa 3');
		expect(sourceName({ provider: '', hostingUrl: '' }, 1)).toBe('Sursa 2');
	});

	it('falls through to the positional name on a malformed url', () => {
		expect(sourceName({ hostingUrl: 'not a url' }, 0)).toBe('Sursa 1');
	});
});

describe('downloadUrl', () => {
	it('turns a Streamtape embed into its download page, filename kept', () => {
		expect(downloadUrl('https://streamtape.com/e/LL3zVdDPW4URLXo')).toBe(
			'https://streamtape.com/v/LL3zVdDPW4URLXo'
		);
		expect(downloadUrl('https://streamtape.com/e/0dyrWxdW4jIbGRK/%5BAnime_Kage%5D_Drifters_-_14.mp4')).toBe(
			'https://streamtape.com/v/0dyrWxdW4jIbGRK/%5BAnime_Kage%5D_Drifters_-_14.mp4'
		);
		expect(downloadUrl('https://streamtape.com/e/abc123/')).toBe('https://streamtape.com/v/abc123/');
	});

	it('turns an Mp4Upload embed into its file page, with or without www', () => {
		expect(downloadUrl('https://www.mp4upload.com/embed-dixua8x6jcib.html')).toBe(
			'https://www.mp4upload.com/dixua8x6jcib'
		);
		expect(downloadUrl('https://mp4upload.com/embed-6y6qh9dcs1c0.html')).toBe(
			'https://www.mp4upload.com/6y6qh9dcs1c0'
		);
	});

	it('turns a MEGA embed into its file page and keeps the key', () => {
		expect(downloadUrl('https://mega.nz/embed/PR8XmArR#k3y_-abc')).toBe('https://mega.nz/file/PR8XmArR#k3y_-abc');
	});

	it('refuses a MEGA link with no decryption key', () => {
		expect(downloadUrl('https://mega.nz/embed/PR8XmArR')).toBeNull();
		expect(downloadUrl('https://mega.nz/#!legacy')).toBeNull();
	});

	it('returns null for hosts left out and for anything malformed', () => {
		expect(downloadUrl('https://voe.sx/e/abcdef')).toBeNull();
		expect(downloadUrl('https://streamtape.com/v/abc')).toBeNull();
		expect(downloadUrl('http://streamtape.com/e/abc')).toBeNull();
		expect(downloadUrl('https://evil.example/streamtape.com/e/abc')).toBeNull();
		expect(downloadUrl('not a url')).toBeNull();
		expect(downloadUrl(undefined)).toBeNull();
	});
});
