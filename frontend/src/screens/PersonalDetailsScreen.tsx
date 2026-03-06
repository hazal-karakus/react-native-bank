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
  ScrollView,
  KeyboardAvoidingView,
  Platform,
} from 'react-native';
import { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { RouteProp } from '@react-navigation/native';
import { RootStackParamList } from '../types';
import { api } from '../services/api';
import * as Sentry from '@sentry/react-native';

type Props = {
  navigation: NativeStackNavigationProp<RootStackParamList, 'PersonalDetails'>;
  route: RouteProp<RootStackParamList, 'PersonalDetails'>;
};

interface FormState {
  firstName: string;
  lastName: string;
  dateOfBirth: string;
  email: string;
}

interface FormErrors {
  firstName?: string;
  lastName?: string;
  dateOfBirth?: string;
  email?: string;
}

const DOB_REGEX = /^\d{4}-\d{2}-\d{2}$/;
const EMAIL_REGEX = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export default function PersonalDetailsScreen({ navigation }: Props) {
  const [form, setForm] = useState<FormState>({
    firstName: '',
    lastName: '',
    dateOfBirth: '',
    email: '',
  });
  const [errors, setErrors] = useState<FormErrors>({});
  const [loading, setLoading] = useState(false);

  const update = (field: keyof FormState) => (value: string) => {
    setForm((f) => ({ ...f, [field]: value }));
    if (errors[field]) setErrors((e) => ({ ...e, [field]: undefined }));
  };

  const autoFill = () => {
    // Only fill if the form is still empty
    if (form.firstName || form.lastName || form.dateOfBirth || form.email) return;
    setForm({
      firstName: 'Jane',
      lastName: 'Smith',
      dateOfBirth: '1990-04-23',
      email: 'jane.smith@example.com',
    });
    setErrors({});
  };

  const validate = (): boolean => {
    const newErrors: FormErrors = {};

    if (!form.firstName.trim()) {
      newErrors.firstName = 'First name is required';
    }
    if (!form.lastName.trim()) {
      newErrors.lastName = 'Last name is required';
    }
    if (!form.dateOfBirth) {
      newErrors.dateOfBirth = 'Date of birth is required';
    } else if (!DOB_REGEX.test(form.dateOfBirth)) {
      newErrors.dateOfBirth = 'Use format YYYY-MM-DD';
    } else {
      const dob = new Date(form.dateOfBirth);
      const today = new Date();
      const age = today.getFullYear() - dob.getFullYear();
      if (isNaN(dob.getTime()) || age < 18) {
        newErrors.dateOfBirth = 'You must be at least 18 years old';
      }
    }
    if (form.email && !EMAIL_REGEX.test(form.email)) {
      newErrors.email = 'Enter a valid email address';
    }

    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async () => {
    if (!validate()) return;

    setLoading(true);
    try {
      // Manual span: registration is the most latency-sensitive step (KYC +
      // ledger write on the backend). This span surfaces the full duration as
      // a named transaction in Sentry Performance so you can track p50/p95
      // and get alerted if registration starts getting slow.
      await Sentry.startSpan(
        { name: 'register', op: 'ui.action.click' },
        () => api.register({
          first_name: form.firstName.trim(),
          last_name: form.lastName.trim(),
          date_of_birth: form.dateOfBirth,
          email: form.email.trim() || undefined,
        }),
      );
      navigation.navigate('Balance');
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Registration failed';
      Alert.alert('Error', message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <SafeAreaView style={styles.container}>
      <StatusBar barStyle="dark-content" backgroundColor={colors.background} />
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}
      >
        <ScrollView
          contentContainerStyle={styles.scroll}
          keyboardShouldPersistTaps="handled"
          showsVerticalScrollIndicator={false}
        >
          <TouchableOpacity style={styles.backButton} onPress={() => navigation.goBack()}>
            <Text style={styles.backArrow}>←</Text>
          </TouchableOpacity>

          <View style={styles.stepBadge}>
            <Text style={styles.stepText}>Step 3 of 3</Text>
          </View>
          <Text style={styles.title}>Your Personal{'\n'}Details</Text>
          <Text style={styles.subtitle}>
            We need a few details to set up your account.
          </Text>

          <View style={styles.formCard}>
            <Field
              label="First Name"
              placeholder="John"
              value={form.firstName}
              onChangeText={update('firstName')}
              onFocus={autoFill}
              error={errors.firstName}
              autoCapitalize="words"
            />
            <Field
              label="Last Name"
              placeholder="Doe"
              value={form.lastName}
              onChangeText={update('lastName')}
              onFocus={autoFill}
              error={errors.lastName}
              autoCapitalize="words"
            />
            <Field
              label="Date of Birth"
              placeholder="1990-06-15"
              value={form.dateOfBirth}
              onChangeText={update('dateOfBirth')}
              onFocus={autoFill}
              error={errors.dateOfBirth}
              hint="Format: YYYY-MM-DD"
              keyboardType="numbers-and-punctuation"
            />
            <Field
              label="Email Address"
              placeholder="john@example.com"
              value={form.email}
              onChangeText={update('email')}
              onFocus={autoFill}
              error={errors.email}
              hint="Optional"
              keyboardType="email-address"
              autoCapitalize="none"
              isLast
            />
          </View>

          <TouchableOpacity
            style={styles.submitButton}
            onPress={handleSubmit}
            disabled={loading}
            activeOpacity={0.85}
          >
            {loading ? (
              <ActivityIndicator color="#fff" />
            ) : (
              <Text style={styles.submitButtonText}>Open My Account →</Text>
            )}
          </TouchableOpacity>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

// ── Field component ───────────────────────────────────────────────────────────

interface FieldProps {
  label: string;
  placeholder: string;
  value: string;
  onChangeText: (v: string) => void;
  onFocus?: () => void;
  error?: string;
  hint?: string;
  keyboardType?: 'default' | 'email-address' | 'numbers-and-punctuation';
  autoCapitalize?: 'none' | 'words' | 'sentences';
  isLast?: boolean;
}

function Field({
  label,
  placeholder,
  value,
  onChangeText,
  onFocus,
  error,
  hint,
  keyboardType = 'default',
  autoCapitalize = 'sentences',
  isLast = false,
}: FieldProps) {
  return (
    <View style={[fieldStyles.wrapper, !isLast && fieldStyles.wrapperBorder]}>
      <View style={fieldStyles.labelRow}>
        <Text style={fieldStyles.label}>{label}</Text>
        {hint && <Text style={fieldStyles.hint}>{hint}</Text>}
      </View>
      <TextInput
        style={[fieldStyles.input, error ? fieldStyles.inputError : null]}
        placeholder={placeholder}
        placeholderTextColor="#B0BAC9"
        value={value}
        onChangeText={onChangeText}
        onFocus={onFocus}
        keyboardType={keyboardType}
        autoCapitalize={autoCapitalize}
        autoCorrect={false}
      />
      {error && <Text style={fieldStyles.errorText}>{error}</Text>}
    </View>
  );
}

const colors = {
  primary: '#0A2463',
  accent: '#4F8EF7',
  background: '#F5F7FF',
  white: '#FFFFFF',
  border: '#DDE3F0',
  textSecondary: '#6B7280',
  error: '#EF4444',
};

const styles = StyleSheet.create({
  flex: { flex: 1 },
  container: {
    flex: 1,
    backgroundColor: colors.background,
  },
  scroll: {
    paddingHorizontal: 24,
    paddingTop: 16,
    paddingBottom: 40,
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
    marginBottom: 24,
  },
  backArrow: {
    fontSize: 20,
    color: colors.primary,
    lineHeight: 24,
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
    marginBottom: 28,
    lineHeight: 22,
  },
  formCard: {
    backgroundColor: colors.white,
    borderRadius: 20,
    paddingHorizontal: 20,
    marginBottom: 24,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.06,
    shadowRadius: 8,
    elevation: 3,
  },
  submitButton: {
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
  submitButtonText: {
    color: colors.white,
    fontSize: 16,
    fontWeight: '700',
  },
});

const fieldStyles = StyleSheet.create({
  wrapper: {
    paddingVertical: 16,
  },
  wrapperBorder: {
    borderBottomWidth: 1,
    borderBottomColor: colors.border,
  },
  labelRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: 6,
  },
  label: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.primary,
    letterSpacing: 0.2,
  },
  hint: {
    fontSize: 12,
    color: '#B0BAC9',
  },
  input: {
    fontSize: 16,
    color: colors.primary,
    paddingVertical: 8,
    borderBottomWidth: 1.5,
    borderBottomColor: 'transparent',
  },
  inputError: {
    borderBottomColor: colors.error,
  },
  errorText: {
    fontSize: 12,
    color: colors.error,
    marginTop: 4,
    fontWeight: '500',
  },
});
