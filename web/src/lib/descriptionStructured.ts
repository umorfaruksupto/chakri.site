// The restructured description a job may carry (internal/ai/descstructure). Written by a
// worker, so every field is optional on the wire until proven otherwise: `sectionsOf` is the
// one place that turns whatever arrived into what the page renders, or nothing.

export interface DescriptionSection {
  kind: string;
  heading: string;
  paragraphs: string[];
  bullets: string[];
}

interface WireSection {
  kind?: unknown;
  heading?: unknown;
  paragraphs?: unknown;
  bullets?: unknown;
}

function strings(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((s): s is string => typeof s === 'string' && s.trim() !== '') : [];
}

/**
 * The renderable sections of a job's structured description, or an empty list when the job
 * has none — the page then renders the original body, exactly as before. A section with no
 * heading or no content is dropped rather than shown empty.
 */
export function sectionsOf(structured: { sections?: unknown } | null | undefined): DescriptionSection[] {
  const raw = structured?.sections;
  if (!Array.isArray(raw)) return [];
  const out: DescriptionSection[] = [];
  for (const s of raw as WireSection[]) {
    const heading = typeof s?.heading === 'string' ? s.heading.trim() : '';
    const paragraphs = strings(s?.paragraphs);
    const bullets = strings(s?.bullets);
    if (!heading || (paragraphs.length === 0 && bullets.length === 0)) continue;
    out.push({ kind: typeof s.kind === 'string' ? s.kind : 'other', heading, paragraphs, bullets });
  }
  return out;
}
