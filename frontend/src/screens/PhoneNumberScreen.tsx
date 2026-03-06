import React, { useState } from 'react';
import {
  View,
  Text,
  TextInput,
  TouchableOpacity,
  StyleSheet,
  SafeAreaView,
  StatusBar,
  ActivityIndicator,
  Alert,
  KeyboardAvoidingView,
  Platform,
} from 'react-native';
import { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { RootStackParamList } from '../types';
import { api } from '../services/api';
import * as Sentry from '@sentry/react-native';

type Props = {
  navigation: NativeStackNavigationProp<RootStackParamList, 'PhoneNumber'>;
};

export default function PhoneNumberScreen({ navigation }: Props) {
  const [phone, setPhone] = useState('');
  const [loading, setLoading] = useState(false);

  const isValid = phone.replace(/\D/g, '').length >= 7;

  const autoFill = () => {
    if (phone) return;
    setPhone('555 012 3456');
  };

  const handleNext = async () => {
    if (!isValid) return;

    const normalized = phone.replace(/\s/g, '');
    setLoading(true);
    try {
      // Manual span: navigation transaction is already closed by the time the
      // user taps "Send Code", so without this there would be no active parent
      // for the fetch. This span is what connects the http.client child to the
      // backend http.server transaction in the Sentry trace waterfall.
      await Sentry.startSpan(
        { name: 'send-otp', op: 'ui.action.click' },
        () => api.sendOTP(normalized),
      );
      navigation.navigate('Verification', { phone: normalized });
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to send OTP';
      Alert.alert('Error', message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <SafeAreaView style={styles.container}>
      <StatusBar barStyle="dark-content" backgroundColor={colors.background} />
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        style={styles.flex}
      >
        <View style={styles.inner}>
          <TouchableOpacity style={styles.backButton} onPress={() => navigation.goBack()}>
            <Text style={styles.backArrow}>←</Text>
          </TouchableOpacity>

          <View style={styles.headerSection}>
            <View style={styles.stepBadge}>
              <Text style={styles.stepText}>Step 1 of 3</Text>
            </View>
            <Text style={styles.title}>Enter your{'\n'}phone number</Text>
            <Text style={styles.subtitle}>
              We'll send a verification code to confirm your number.
            </Text>
          </View>

          <View style={styles.inputSection}>
            <Text style={styles.inputLabel}>Phone Number</Text>
            <View style={styles.inputRow}>
              <View style={styles.countryCode}>
                <Text style={styles.countryCodeText}>+1</Text>
              </View>
              <TextInput
                style={styles.input}
                placeholder="(555) 000-0000"
                placeholderTextColor="#B0BAC9"
                keyboardType="phone-pad"
                value={phone}
                onChangeText={setPhone}
                onFocus={autoFill}
                maxLength={15}
              />
            </View>
          </View>

          <TouchableOpacity
            style={[styles.nextButton, !isValid && styles.nextButtonDisabled]}
            onPress={handleNext}
            disabled={!isValid || loading}
            activeOpacity={0.85}
          >
            {loading ? (
              <ActivityIndicator color="#fff" />
            ) : (
              <Text style={styles.nextButtonText}>Send Code →</Text>
            )}
          </TouchableOpacity>
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const colors = {
  primary: '#0A2463',
  accent: '#4F8EF7',
  background: '#F5F7FF',
  white: '#FFFFFF',
  border: '#DDE3F0',
  textSecondary: '#6B7280',
};

const styles = StyleSheet.create({
  flex: { flex: 1 },
  container: {
    flex: 1,
    backgroundColor: colors.background,
  },
  inner: {
    flex: 1,
    paddingHorizontal: 24,
    paddingTop: 16,
  },
  backButton: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: 12,
    backgroundColor: colors.white,
    borderWidth: 1,
    borderColor: colors.border,
  },
  backArrow: {
    fontSize: 20,
    color: colors.primary,
    lineHeight: 24,
  },
  headerSection: {
    marginTop: 32,
    marginBottom: 40,
  },
  stepBadge: {
    backgroundColor: '#E8EFFE',
    paddingHorizontal: 12,
    paddingVertical: 4,
    borderRadius: 20,
    alignSelf: 'flex-start',
    marginBottom: 16,
  },
  stepText: {
    fontSize: 13,
    color: colors.accent,
    fontWeight: '600',
  },
  title: {
    fontSize: 30,
    fontWeight: '800',
    color: colors.primary,
    lineHeight: 38,
    marginBottom: 10,
  },
  subtitle: {
    fontSize: 15,
    color: colors.textSecondary,
    lineHeight: 22,
  },
  inputSection: {
    marginBottom: 32,
  },
  inputLabel: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.primary,
    marginBottom: 8,
    letterSpacing: 0.3,
  },
  inputRow: {
    flexDirection: 'row',
    backgroundColor: colors.white,
    borderRadius: 14,
    borderWidth: 1.5,
    borderColor: colors.border,
    overflow: 'hidden',
  },
  countryCode: {
    paddingHorizontal: 16,
    justifyContent: 'center',
    borderRightWidth: 1.5,
    borderRightColor: colors.border,
    backgroundColor: '#F0F4FF',
  },
  countryCodeText: {
    fontSize: 16,
    fontWeight: '600',
    color: colors.primary,
  },
  input: {
    flex: 1,
    paddingHorizontal: 16,
    paddingVertical: 16,
    fontSize: 16,
    color: colors.primary,
  },
  nextButton: {
    backgroundColor: colors.primary,
    borderRadius: 14,
    paddingVertical: 18,
    alignItems: 'center',
    shadowColor: colors.primary,
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.25,
    shadowRadius: 8,
    elevation: 6,
  },
  nextButtonDisabled: {
    backgroundColor: '#B0BAC9',
    shadowOpacity: 0,
    elevation: 0,
  },
  nextButtonText: {
    color: colors.white,
    fontSize: 16,
    fontWeight: '700',
  },
});
