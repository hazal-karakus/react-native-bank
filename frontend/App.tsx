import * as Sentry from '@sentry/react-native';
import { StatusBar } from 'expo-status-bar';
import AppNavigator, { navigationIntegration } from './src/navigation/AppNavigator';

Sentry.init({
  dsn: process.env.EXPO_PUBLIC_SENTRY_DSN,
  integrations: [
    navigationIntegration,
    Sentry.mobileReplayIntegration(),
    Sentry.httpClientIntegration({
      failedRequestStatusCodes: [[500, 599]],
      failedRequestTargets: ['10.0.2.2'],
    }),
  ],
  tracesSampleRate: 1.0,
  replaysSessionSampleRate: 1.0,
  replaysOnErrorSampleRate: 1.0,
  tracePropagationTargets: ['localhost', '10.0.2.2'],
});

function App() {
  return (
    <>
      <StatusBar style="auto" />
      <AppNavigator />
    </>
  );
}

export default Sentry.wrap(App);
