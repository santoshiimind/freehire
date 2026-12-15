// The site's FAQ content — the single source for both the visible section
// (HomeClosing.svelte) and the FAQPage JSON-LD. Google requires the schema's answers to
// match the on-page text, so they share this. Both now render on /about, which is
// where HomeView moved when the homepage became the job feed; the schema has to
// follow the visible copy, so it must not be emitted from a page that no longer
// shows it. Answers are written answer-first and stay honest to what the product does.

import type { FaqItem } from './seo';

export const HOME_FAQ: FaqItem[] = [
  {
    question: 'What is AI Job Copilot?',
    answer:
      'AI Job Copilot is a free, open-source tech job aggregator. It pulls tech job postings straight from company career boards — Greenhouse, Lever, Ashby, Teamtailor and more — removes duplicates, and tags each role with its stack, seniority, salary and location, so you search jobs, not job boards.',
  },
  {
    question: 'Is AI Job Copilot free to use?',
    answer:
      'Yes. The free tier is free for good, and the code is open source under the MIT license: search and browse every job, track your applications, search from your AI agent over MCP or the CLI, and get your top five matches by email each day. Pro is a paid upgrade for unlimited matches, instant alerts and the AI tools. There are no sponsored listings and no résumé harvesting — it works for job seekers, not recruiters.',
  },
  {
    question: 'Where do the job listings come from?',
    answer:
      'Listings come directly from companies’ public applicant tracking systems (ATS), such as Greenhouse, Lever, Ashby, Teamtailor and SuccessFactors. Every posting is normalized to one schema and deduplicated, so the same role never appears twice across boards.',
  },
  {
    question: 'How is AI Job Copilot different from other job boards?',
    answer:
      'Unlike traditional job boards, AI Job Copilot sources jobs directly from company career pages instead of paid listings, so nothing can pay to rank above you. Because it is open source, anyone can add a new company or ATS source.',
  },
  {
    question: 'Can I use AI Job Copilot from the command line or with AI agents?',
    answer:
      'Yes. AI Job Copilot offers a CLI and an HTTP API, so a script or an AI agent can search, open and track jobs over the same interface — no browser needed. Create an API key and add --json for machine-readable output.',
  },
  {
    question: 'How do I get notified about new jobs?',
    answer:
      'Save a search — your stack, seniority, region and salary — and subscribe to it. When a matching job is added, AI Job Copilot sends it to you on Telegram as a tidy digest, so the openings come to you.',
  },
];
