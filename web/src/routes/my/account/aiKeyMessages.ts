import { defineMessages } from '#lib/i18n/t.js';

export const aiKeyMessages = defineMessages(
  {
    heading: 'Your AI key',
    requiredIntro:
      'AI features (CV reading, match analysis, the assistant, cover letters) run on your own AI provider key, so you pay the provider directly and only for what you use. Add one below to turn them on.',
    optionalIntro:
      'Use your own AI provider key for AI features. You pay the provider directly and only for what you use.',
    unavailable: 'Adding your own key is not available right now.',
    providerLabel: 'Provider',
    providerPlaceholder: 'Choose to fill in the details…',
    providerCustom: 'Other (OpenAI-compatible)',
    baseUrlLabel: 'Base URL',
    modelLabel: 'Model',
    keyLabel: 'API key',
    keyKeepPlaceholder: 'Leave empty to keep the saved key',
    keyEnding: 'key ending',
    privacyNote:
      'Your key is encrypted and never shown again. It is only used to call the provider you chose, for your own requests.',
    save: 'Verify and save',
    verifying: 'Checking your key…',
    saved: 'Saved. AI features are on for your account.',
    change: 'Change',
    remove: 'Remove key',
    cancel: 'Cancel',
    genericError: 'Something went wrong. Please try again.',
  },
  {},
);
