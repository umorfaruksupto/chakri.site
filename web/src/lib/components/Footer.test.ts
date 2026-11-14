import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// A SOURCE-TEXT AUDIT, not a mounted-component test — web/ has no component-test
// infrastructure at all (see jobActionStrip.test.ts's own comment: no Svelte
// plugin, no DOM in vitest.config.ts).
//
// The account shell (/my/*) needed a footer, but not the marketing one: the four
// link columns, the popular-collections strip are noise
// next to an app surface with its own sidebar nav. `compact` keeps everything below
// the bottom bar (copyright, cookie settings, social links, open-source note) and
// drops the rest, reusing the bottom bar's own markup rather than forking a second
// component.
const SOURCE = readFileSync(join(import.meta.dirname, 'Footer.svelte'), 'utf8');

// The offset of the `{/if}` that closes the `{#if !compact}` block.
const GUARD_END = SOURCE.indexOf('{/if}', SOURCE.indexOf('{#if !compact}'));

describe('Footer compact mode', () => {
  it('declares a compact prop defaulting to false', () => {
    expect(SOURCE).toMatch(/let\s*\{\s*compact\s*=\s*false\s*\}/);
  });

  it('skips the link groups and popular collections when compact', () => {
    const groupsAt = SOURCE.indexOf('{#each groups as group');
    const guardAt = SOURCE.lastIndexOf('{#if !compact}', groupsAt);
    expect(guardAt, 'expected an {#if !compact} guard before the link groups').toBeGreaterThan(-1);

    const popularAt = SOURCE.indexOf('{#each popular as collection');
    expect(popularAt, 'expected the popular collections to be rendered').toBeGreaterThan(-1);
    expect(GUARD_END, 'expected the {#if !compact} guard to still be open at the popular collections').toBeGreaterThan(popularAt);
  });

  it('still renders the bottom bar (copyright, cookie settings, social, open-source note) unconditionally', () => {
    const bottomBar = SOURCE.slice(GUARD_END);
    expect(bottomBar).toContain('©');
    expect(bottomBar).toContain('Cookie settings');
    expect(bottomBar).toContain('SOCIAL_LINKS');
    expect(bottomBar).not.toMatch(/github\.com|View source on GitHub/);
  });

  it("only borders the bottom bar's own top when compact (no divider from a section that isn't rendered)", () => {
    const commentAt = SOURCE.indexOf('Bottom bar:');
    const innerDivAt = SOURCE.indexOf('mx-auto flex max-w-6xl flex-col');
    const wrapperOpenTag = SOURCE.slice(commentAt, innerDivAt);
    expect(wrapperOpenTag).toContain('compact ?');
  });
});

describe('Footer external links', () => {
  it('shows no Product Hunt badge or app/extension store cards', () => {
    expect(SOURCE).not.toMatch(/Product Hunt|producthunt|App Store|Chrome Web Store|Firefox/i);
    expect(SOURCE).not.toMatch(/apps\.apple\.com|chromewebstore\.google\.com|addons\.mozilla\.org/);
  });

  it('links Dictionary immediately after Skills glossary', () => {
    const skills = SOURCE.indexOf("label: 'Skills glossary'");
    const dictionary = SOURCE.indexOf("label: 'Dictionary'");
    const recruiters = SOURCE.indexOf("label: 'Recruiters'");
    expect(skills).toBeGreaterThan(-1);
    expect(dictionary).toBeGreaterThan(skills);
    expect(recruiters).toBeGreaterThan(dictionary);
    expect(SOURCE.slice(dictionary, recruiters)).toContain("resolve('/dictionary')");
  });

  it('has no GitHub, LinkedIn, or Discord social destination', () => {
    expect(SOURCE).not.toMatch(/github\.com|linkedin\.com|discord\.gg/);
  });
});
