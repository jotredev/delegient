// Default Sentry DSN for the mobile app. It is empty: no DSN ships in the
// source, so the mobile app sends no error reports unless a build sets
// EXPO_PUBLIC_SENTRY_DSN (own Sentry project). An empty value disables capture. The Expo plugin requires a native prebuild for a shipped binary.
export const DEFAULT_SENTRY_DSN = "";
