// No PostHog project key ships in the source. An empty key means no analytics
// are sent from the desktop app. A build opts in with VITE_DELEGIENT_POSTHOG_KEY
// (renderer, exit feedback) and DELEGIENT_TELEMETRY_POSTHOG_KEY (daemon).
export const DEFAULT_POSTHOG_PROJECT_KEY = "";
export const DEFAULT_POSTHOG_HOST = "https://us.i.posthog.com";
