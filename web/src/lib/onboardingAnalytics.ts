import { type Answers, matchSkills } from './onboardingFlow';
import type { OnboardingParse } from './types';

/**
 * Analytics payload for the onboarding "match_run" event.
 *
 * Important: keep this free of CV-derived free-text queries, filenames, or notes.
 * The goal is to make the event useful for funnels without exposing personal data.
 */
export function matchRunTrackProps(parse: OnboardingParse, answers: Answers, days: number) {
  const challenge = answers.challenge ?? [];
  return {
    slug: 'onboarding',
    posted_within_days: days,
    where: answers.where ?? 'any',
    challenge_count: challenge.length,
    visa_sponsorship: challenge.includes('visa_sponsorship'),
    remote_flexible: challenge.includes('remote_flexible'),
    skills_count: matchSkills(parse).length,
  };
}

/** Analytics payload for the onboarding "search" event (post-match). */
export function searchTrackProps(jobsFound: number) {
  return {
    jobs_found: jobsFound,
    facets: 0,
  };
}
