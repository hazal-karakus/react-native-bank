import React, { useState, useRef, useEffect } from 'react';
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
import { RouteProp } from '@react-navigation/native';
import { RootStackParamList } from '../types';
import { api, setAuthToken } from '../services/api';
import * as Sentry from '@sentry/react-native';

type Props = {
  navigation: NativeStackNavigationProp<RootStackParamList, 'Verification'>;
  route: RouteProp<RootStackParamList, 'Verification'>;
};

const OTP_LENGTH = 6;

export default function VerificationScreen({ navigation, route }: Props) {
  const { phone } = route.params;
  const [otp, setOtp] = useState<string[]>(Array(OTP_LENGTH).fill(''));
  const [loading, setLoading] = useState(false);
  const [resendTimer, setResendTimer] = useState(30);
  const inputs = useRef<(TextInput | null)[]>([]);

  // Countdown for resend button
  useEffect(() => {
    if (resendTimer <= 0) return;
    const id = setTimeout(() => setResendTimer((t) => t - 1), 1000);
    return () => clearTimeout(id);
  }, [resendTimer]);

  const autoFill = () => {
    const code = Array.from({ length: OTP_LENGTH }, () =>
      String(Math.floor(Math.random() * 10))
    );
    setOtp(code);
    // Move focus to the last box so the keyboard stays visible
    inputs.current[OTP_LENGTH - 1]?.focus();
  };

  const handleChange = (value: string, index: number) => {
    if (!/^\d*$/.test(value)) return; // digits only

    const next = [...otp];

    if (value.length > 1) {
      // Handle paste of full code
      const digits = value.slice(0, OTP_LENGTH).split('');
      digits.forEach((d, i) => {
        if (i < OTP_LENGTH) next[i] = d;
      });
      setOtp(next);
      inputs.current[Math.min(digits.length, OTP_LENGTH - 1)]?.focus();
      return;
    }

    next[index] = value;
    setOtp(next);

    if (value && index < OTP_LENGTH - 1) {
      inputs.current[index + 1]?.focus();
    }
  };

  const handleKeyPress = (key: string, index: number) => {
    if (key === 'Backspace' && !otp[index] && index > 0) {
      const next = [...otp];
      next[index - 1] = '';
      setOtp(next);
      inputs.current[index - 1]?.focus();
    }
  };

  const handleVerify = async () => {
    const code = otp.join('');
    if (code.length < OTP_LENGTH) return;

    setLoading(true);
    try {
      // Manual span: gives Sentry visibility into how long OTP verification
      // takes as a distinct user action, separate from time spent on screen.
      const res = await Sentry.startSpan(
        { name: 'verify-otp', op: 'ui.action.click' },
        async (span) => {
          try {
            return await api.verifyOTP(phone, code);
          } catch (err) {
            // Explicitly mark the span as error so the ui.action.click row
            // turns red in the Sentry trace view, not just the backend spans.
            span.setStatus({ code: 2, message: 'internal_error' });
            throw err;
          }
        },
      );
      setAuthToken(res.token);
      navigation.navigate('PersonalDetails', { phone, token: res.token });
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Verification failed';
      Alert.alert('Verification Failed', message);
      setOtp(Array(OTP_LENGTH).fill(''));
      inputs.current[0]?.focus();
    } finally {
      setLoading(false);
    }
  };

  const handleResend = async () => {
    try {
      // Manual span: tracks resend as a separate user action so you can
      // compare resend latency vs initial send in Sentry Performance.
      await Sentry.startSpan(
        { name: 'resend-otp', op: 'ui.action.click' },
        () => api.sendOTP(phone),
      );
      setResendTimer(30);
      setOtp(Array(OTP_LENGTH).fill(''));
      inputs.current[0]?.focus();
    } catch {
      Alert.alert('Error', 'Could not resend code. Please try again.');
    }
  };

  const codeComplete = otp.every((d) => d !== '');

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
              <Text style={styles.stepText}>Step 2 of 3</Text>
            </View>
            <Text style={styles.title}>Verification{'\n'}Code</Text>
            <Text style={styles.subtitle}>
              Enter the 6-digit code sent to{'\n'}
              <Text style={styles.phoneHighlight}>{phone}</Text>
            </Text>
          </View>

          <View style={styles.otpRow}>
            {otp.map((digit, i) => (
              <TextInput
                key={i}
                ref={(ref) => { inputs.current[i] = ref; }}
                style={[styles.otpBox, digit ? styles.otpBoxFilled : null]}
                value={digit}
                onChangeText={(v) => handleChange(v, i)}
                onKeyPress={({ nativeEvent }) => handleKeyPress(nativeEvent.key, i)}
                onFocus={autoFill}
                keyboardType="number-pad"
                maxLength={1}
                selectTextOnFocus
              />
            ))}
          </View>

          <TouchableOpacity
            style={[styles.verifyButton, !codeComplete && styles.verifyButtonDisabled]}
            onPress={handleVerify}
            disabled={!codeComplete || loading}
            activeOpacity={0.85}
          >
            {loading ? (
              <ActivityIndicator color="#fff" />
            ) : (
              <Text style={styles.verifyButtonText}>Verify →</Text>
            )}
          </TouchableOpacity>

          <View style={styles.resendRow}>
            <Text style={styles.resendLabel}>Didn't receive a code? </Text>
            {resendTimer > 0 ? (
              <Text style={styles.resendTimer}>Resend in {resendTimer}s</Text>
            ) : (
              <TouchableOpacity onPress={handleResend}>
                <Text style={styles.resendLink}>Resend</Text>
              </TouchableOpacity>
            )}
          </View>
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
    marginBottom: 24,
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
  phoneHighlight: {
    color: colors.primary,
    fontWeight: '600',
  },
  otpRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    marginBottom: 36,
  },
  otpBox: {
    width: 50,
    height: 58,
    borderRadius: 14,
    borderWidth: 1.5,
    borderColor: colors.border,
    backgroundColor: colors.white,
    textAlign: 'center',
    fontSize: 22,
    fontWeight: '700',
    color: colors.primary,
  },
  otpBoxFilled: {
    borderColor: colors.accent,
    backgroundColor: '#EEF3FF',
  },
  verifyButton: {
    backgroundColor: colors.primary,
    borderRadius: 14,
    paddingVertical: 18,
    alignItems: 'center',
    marginBottom: 20,
    shadowColor: colors.primary,
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.25,
    shadowRadius: 8,
    elevation: 6,
  },
  verifyButtonDisabled: {
    backgroundColor: '#B0BAC9',
    shadowOpacity: 0,
    elevation: 0,
  },
  verifyButtonText: {
    color: colors.white,
    fontSize: 16,
    fontWeight: '700',
  },
  resendRow: {
    flexDirection: 'row',
    justifyContent: 'center',
    alignItems: 'center',
  },
  resendLabel: {
    fontSize: 14,
    color: colors.textSecondary,
  },
  resendTimer: {
    fontSize: 14,
    color: '#B0BAC9',
    fontWeight: '600',
  },
  resendLink: {
    fontSize: 14,
    color: colors.accent,
    fontWeight: '700',
  },
});
