import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// A SOURCE-TEXT AUDIT, not a mounted-component test — web/ has no component-test
// infrastructure at all (see jobActionStrip.test.ts's own comment: no Svelte
// plugin, no DOM in vitest.config.ts).
//
// The account shell (/my/*) needed a footer, but not the marketing one: the four
// link columns, the popular-collections strip and the Product Hunt badge are noise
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

  it('skips the link groups, popular collections, and Product Hunt badge when compact', () => {
    const groupsAt = SOURCE.indexOf('{#each groups as group');
    const guardAt = SOURCE.lastIndexOf('{#if !compact}', groupsAt);
    expect(guardAt, 'expected an {#if !compact} guard before the link groups').toBeGreaterThan(-1);

    const producthuntAt = SOURCE.indexOf('productHunt');
    expect(GUARD_END, 'expected the {#if !compact} guard to still be open at the Product Hunt badge').toBeGreaterThan(producthuntAt);
  });

  it('still renders the bottom bar (copyright, cookie settings, social, open-source note) unconditionally', () => {
    const bottomBar = SOURCE.slice(GUARD_END);
    expect(bottomBar).toContain('©');
    expect(bottomBar).toContain('Cookie settings');
    expect(bottomBar).toContain('SOCIAL_LINKS');
    expect(bottomBar).not.toMatch(/github\.com|View source on GitHub/);
  });

  it('skips the store buttons when compact — they sit in the same guarded block', () => {
    const eachAt = SOURCE.indexOf('{#each stores as store');
    // Asserted before the comparison, not folded into it: indexOf answers -1 when the
    // block is gone, and -1 is less than any offset — so deleting the store buttons
    // outright would have satisfied "they are inside the guard".
    expect(eachAt, 'expected the store buttons to be rendered at all').toBeGreaterThan(-1);
    expect(eachAt).toBeGreaterThan(SOURCE.indexOf('{#if !compact}'));
    expect(eachAt).toBeLessThan(SOURCE.indexOf('{/if}', eachAt));
  });

  it("only borders the bottom bar's own top when compact (no divider from a section that isn't rendered)", () => {
    const commentAt = SOURCE.indexOf('Bottom bar:');
    const innerDivAt = SOURCE.indexOf('mx-auto flex max-w-6xl flex-col');
    const wrapperOpenTag = SOURCE.slice(commentAt, innerDivAt);
    expect(wrapperOpenTag).toContain('compact ?');
  });
});

describe('Footer external links', () => {
  it('keeps the Product Hunt badge visible without making it a link', () => {
    expect(SOURCE).toContain('Product Hunt featured badge');
    expect(SOURCE).not.toContain('productHunt.href');
    expect(SOURCE).not.toContain('producthunt.com/posts');
  });

  it('keeps store placeholders visible without store destinations', () => {
    for (const label of ['App Store', 'Chrome Web Store', 'Firefox']) expect(SOURCE).toContain(label);
    expect(SOURCE).not.toMatch(/apps\.apple\.com|chromewebstore\.google\.com|addons\.mozilla\.org/);
    expect(SOURCE).not.toMatch(/href=.*store/i);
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
