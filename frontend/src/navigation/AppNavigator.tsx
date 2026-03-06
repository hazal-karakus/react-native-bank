import React, { useRef } from 'react';
import { NavigationContainer } from '@react-navigation/native';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import * as Sentry from '@sentry/react-native';

import { RootStackParamList } from '../types';
import WelcomeScreen from '../screens/WelcomeScreen';
import PhoneNumberScreen from '../screens/PhoneNumberScreen';
import VerificationScreen from '../screens/VerificationScreen';
import PersonalDetailsScreen from '../screens/PersonalDetailsScreen';
import BalanceScreen from '../screens/BalanceScreen';

const Stack = createNativeStackNavigator<RootStackParamList>();

// Exported so App.tsx can pass it to Sentry.init({ integrations: [...] })
export const navigationIntegration = Sentry.reactNavigationIntegration({
  enableTimeToInitialDisplay: true,
});

export default function AppNavigator() {
  const navigationRef = useRef(null);

  return (
    <NavigationContainer
      ref={navigationRef}
      onReady={() =>
        navigationIntegration.registerNavigationContainer(navigationRef)
      }
    >
      <Stack.Navigator
        initialRouteName="Welcome"
        screenOptions={{ headerShown: false, animation: 'slide_from_right' }}
      >
        <Stack.Screen name="Welcome" component={WelcomeScreen} />
        <Stack.Screen name="PhoneNumber" component={PhoneNumberScreen} />
        <Stack.Screen name="Verification" component={VerificationScreen} />
        <Stack.Screen name="PersonalDetails" component={PersonalDetailsScreen} />
        <Stack.Screen name="Balance" component={BalanceScreen} />
      </Stack.Navigator>
    </NavigationContainer>
  );
}
