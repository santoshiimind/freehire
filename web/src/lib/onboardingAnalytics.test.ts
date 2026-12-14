import { describe, expect, it } from 'vitest';

import type { Answers } from './onboardingFlow';
import type { OnboardingParse } from './types';
import { matchRunTrackProps, searchTrackProps } from './onboardingAnalytics';

function parseFixture(overrides: Partial<OnboardingParse> = {}): OnboardingParse {
  return {
    structured_available: true,
    first_name: 'Ana',
    headline: 'Backend engineer',
    country: 'br',
    total_years: 9,
    companies: ['Nubank', 'Stone'],
    skills: ['go', 'kubernetes'],
    categories: ['backend'],
    seniority: 'senior',
    report: {
      overall: 64,
      potential: 88,
      reviewed: false,
      strong_keywords: [],
      recommended_keywords: [],
      categories: [
        {
          id: 'impact',
          label: 'Impact',
          score: 5,
          max: 20,
          items: [{ points: 0, text: 'Quantify results', status: 'fail' }],
        },
      ],
    },
    ...overrides,
  };
}

describe('onboardingAnalytics', () => {
  it('builds match_run props without q, filename, or free-text/cv notes', () => {
    const parse = parseFixture();
    const answers: Answers = { where: 'remote', challenge: [] };

    const props = matchRunTrackProps(parse, answers, 7);

    expect(props).toEqual({
      slug: 'onboarding',
      posted_within_days: 7,
      where: 'remote',
      challenge_count: 0,
      visa_sponsorship: false,
      remote_flexible: false,
      skills_count: 2,
    });

    expect(props).not.toHaveProperty('q');
    expect(JSON.stringify(props)).not.toContain('cv.pdf');
    expect(JSON.stringify(props)).not.toContain('Ana'); // names are CV-derived; this should stay out of props
  });

  it('sets the correct bounded booleans from the in-your-way challenge codes', () => {
    const parse = parseFixture();
    const answers: Answers = {
      where: 'country',
      challenge: ['visa_sponsorship', 'remote_flexible'],
    };

    const props = matchRunTrackProps(parse, answers, 30);

    expect(props).toEqual(
      expect.objectContaining({
        posted_within_days: 30,
        where: 'country',
        challenge_count: 2,
        visa_sponsorship: true,
        remote_flexible: true,
        skills_count: 2,
      }),
    );
    expect(props).not.toHaveProperty('q');
  });

  it('builds search props as jobs_found + bounded facets', () => {
    const props = searchTrackProps(526);
    expect(props).toEqual({ jobs_found: 526, facets: 0 });
    expect(props).not.toHaveProperty('q');
  });
});
