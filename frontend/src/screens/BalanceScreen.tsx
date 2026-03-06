import React, { useEffect, useState } from 'react';
import {
  View,
  Text,
  StyleSheet,
  SafeAreaView,
  StatusBar,
  ScrollView,
  ActivityIndicator,
  Alert,
  TouchableOpacity,
} from 'react-native';
import { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { RootStackParamList } from '../types';
import * as Sentry from '@sentry/react-native';
import { api, BalanceResponse, Transaction, clearAuthToken } from '../services/api';

type Props = {
  navigation: NativeStackNavigationProp<RootStackParamList, 'Balance'>;
};

const QUICK_ACTIONS = [
  { icon: '↑', label: 'Send' },
  { icon: '↓', label: 'Receive' },
  { icon: '⊕', label: 'Top Up' },
  { icon: '⋯', label: 'More' },
];

export default function BalanceScreen({ navigation }: Props) {
  const [data, setData] = useState<BalanceResponse | null>(null);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [loadingBalance, setLoadingBalance] = useState(true);
  const [loadingTransactions, setLoadingTransactions] = useState(false);

  // ── 1. Load balance ─────────────────────────────────────────────────────────
  // Manual span: the navigation transaction closes on mount, before this fetch
  // fires. Without the span wrapper, the http.client call has no parent and
  // gets dropped from the trace. The span also gives Sentry a named, trackable
  // transaction ("load-balance") you can alert on in Performance.
  useEffect(() => {
    Sentry.startSpan(
      { name: 'load-balance', op: 'ui.load' },
      () => api.getBalance(),
    )
      .then(setData)
      .catch((err: unknown) => {
        const message = err instanceof Error ? err.message : 'Failed to load balance';
        Alert.alert('Error', message);
      })
      .finally(() => setLoadingBalance(false));
  }, []);

  // ── 2. Load transactions via N+1 pattern ─────────────────────────────────────
  // Step 1: fetch the list of transaction IDs (1 request)
  // Step 2: for each ID, fetch full details individually (N requests)
  // Total: 1 + N requests instead of 1 — classic N+1 problem.
  //
  // Manual span: groups all N+1 fetches under a single "load-transactions"
  // parent so Sentry can detect the repeated pattern. Without this, the calls
  // are flat siblings and Sentry can't tell they're related.
  useEffect(() => {
    if (loadingBalance) return; // wait for balance to load first

    setLoadingTransactions(true);

    Sentry.startSpan(
      { name: 'load-transactions', op: 'ui.load' },
      async () => {
        const { transaction_ids } = await api.listTransactionIds();
        // N+1: fire one request per transaction ID
        // Each hits the slow-query endpoint (missing index → full table scan)
        const details = await Promise.all(
          transaction_ids.map(({ id }) => api.getTransaction(id))
        );
        setTransactions(details.map((r) => r.transaction));
      },
    )
      .catch((err: unknown) => {
        const message = err instanceof Error ? err.message : 'Failed to load transactions';
        Alert.alert('Error', message);
      })
      .finally(() => setLoadingTransactions(false));
  }, [loadingBalance]);

  const handleLogout = () => {
    clearAuthToken();
    navigation.reset({ index: 0, routes: [{ name: 'Welcome' }] });
  };

  if (loadingBalance) {
    return (
      <View style={styles.loadingContainer}>
        <ActivityIndicator size="large" color={colors.primary} />
        <Text style={styles.loadingText}>Loading your account…</Text>
      </View>
    );
  }

  const firstName = data?.user.first_name ?? '';
  const balance = data?.account.balance ?? 0;
  const currency = data?.account.currency ?? 'USD';
  const iban = data?.account.iban ?? '';

  return (
    <SafeAreaView style={styles.container}>
      <StatusBar barStyle="light-content" backgroundColor={colors.primary} />

      {/* ── Header ─────────────────────────────────────────── */}
      <View style={styles.header}>
        <View>
          <Text style={styles.greeting}>Good morning,</Text>
          <Text style={styles.userName}>{firstName} 👋</Text>
        </View>
        <TouchableOpacity style={styles.logoutButton} onPress={handleLogout}>
          <Text style={styles.logoutText}>Sign out</Text>
        </TouchableOpacity>
      </View>

      <ScrollView showsVerticalScrollIndicator={false}>
        {/* ── Balance Card ────────────────────────────────────── */}
        <View style={styles.balanceCard}>
          <Text style={styles.balanceLabel}>Total Balance</Text>
          <Text style={styles.balanceAmount}>
            {currency === 'USD' ? '$' : currency}{' '}
            {balance.toLocaleString('en-US', {
              minimumFractionDigits: 2,
              maximumFractionDigits: 2,
            })}
          </Text>
          <View style={styles.ibanRow}>
            <Text style={styles.ibanLabel}>IBAN</Text>
            <Text style={styles.ibanValue}>{iban}</Text>
          </View>
          <View style={styles.cardShine1} />
          <View style={styles.cardShine2} />
        </View>

        {/* ── Quick Actions ───────────────────────────────────── */}
        <View style={styles.quickActionsRow}>
          {QUICK_ACTIONS.map((action) => (
            <TouchableOpacity
              key={action.label}
              style={styles.quickAction}
              activeOpacity={0.7}
              onPress={
                action.label === 'Send'
                  ? () => {
                      Sentry.captureException(
                        new Error('Send payment failed: feature not yet implemented')
                      );
                      Alert.alert('Error', 'Send payment failed: feature not yet implemented');
                    }
                  : undefined
              }
            >
              <View style={styles.quickActionIcon}>
                <Text style={styles.quickActionIconText}>{action.icon}</Text>
              </View>
              <Text style={styles.quickActionLabel}>{action.label}</Text>
            </TouchableOpacity>
          ))}
        </View>

        {/* ── Account Info ────────────────────────────────────── */}
        <View style={styles.sectionCard}>
          <Text style={styles.sectionTitle}>Account Details</Text>
          <Row label="Account Type" value="Checking" />
          <Row label="Phone" value={data?.user.phone ?? ''} />
          <Row label="Currency" value={currency} isLast />
        </View>

        {/* ── Recent Transactions ─────────────────────────────── */}
        <View style={styles.sectionCard}>
          <Text style={styles.sectionTitle}>Recent Transactions</Text>

          {loadingTransactions ? (
            <View style={styles.txLoading}>
              <ActivityIndicator size="small" color={colors.accent} />
              <Text style={styles.txLoadingText}>Loading transactions…</Text>
            </View>
          ) : transactions.length === 0 ? (
            <Text style={styles.txEmpty}>No transactions yet.</Text>
          ) : (
            transactions.map((tx, i) => (
              <View
                key={tx.id}
                style={[styles.txRow, i === transactions.length - 1 && styles.txRowLast]}
              >
                <View
                  style={[
                    styles.txDot,
                    tx.type === 'credit' ? styles.txDotCredit : styles.txDotDebit,
                  ]}
                />
                <View style={styles.txInfo}>
                  <Text style={styles.txLabel}>{tx.description}</Text>
                  <Text style={styles.txDate}>{formatDate(tx.date)}</Text>
                </View>
                <Text
                  style={[
                    styles.txAmount,
                    tx.type === 'credit' ? styles.txAmountCredit : styles.txAmountDebit,
                  ]}
                >
                  {tx.type === 'credit' ? '+' : ''}
                  {tx.amount.toLocaleString('en-US', {
                    minimumFractionDigits: 2,
                    maximumFractionDigits: 2,
                  })}
                </Text>
              </View>
            ))
          )}
        </View>

        <View style={styles.bottomPad} />
      </ScrollView>
    </SafeAreaView>
  );
}

// ── Helpers ───────────────────────────────────────────────────────────────────

function formatDate(isoDate: string): string {
  const date = new Date(isoDate);
  const today = new Date();
  const yesterday = new Date(today);
  yesterday.setDate(today.getDate() - 1);

  if (date.toDateString() === today.toDateString()) return 'Today';
  if (date.toDateString() === yesterday.toDateString()) return 'Yesterday';
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
}

function Row({ label, value, isLast = false }: { label: string; value: string; isLast?: boolean }) {
  return (
    <View style={[rowStyles.wrapper, !isLast && rowStyles.border]}>
      <Text style={rowStyles.label}>{label}</Text>
      <Text style={rowStyles.value}>{value}</Text>
    </View>
  );
}

// ── Design tokens ─────────────────────────────────────────────────────────────

const colors = {
  primary: '#0A2463',
  accent: '#4F8EF7',
  background: '#F5F7FF',
  white: '#FFFFFF',
  border: '#DDE3F0',
  textSecondary: '#6B7280',
  credit: '#10B981',
  debit: '#EF4444',
};

const styles = StyleSheet.create({
  loadingContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.background,
    gap: 12,
  },
  loadingText: { fontSize: 15, color: colors.textSecondary },
  container: { flex: 1, backgroundColor: colors.background },
  header: {
    backgroundColor: colors.primary,
    paddingHorizontal: 24,
    paddingTop: 12,
    paddingBottom: 20,
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'flex-start',
  },
  greeting: { fontSize: 14, color: 'rgba(255,255,255,0.6)' },
  userName: { fontSize: 22, fontWeight: '700', color: colors.white },
  logoutButton: {
    backgroundColor: 'rgba(255,255,255,0.15)',
    paddingHorizontal: 14,
    paddingVertical: 6,
    borderRadius: 20,
    marginTop: 4,
  },
  logoutText: { fontSize: 13, color: colors.white, fontWeight: '600' },
  balanceCard: {
    backgroundColor: colors.primary,
    marginHorizontal: 20,
    borderRadius: 24,
    padding: 28,
    marginTop: -8,
    marginBottom: 20,
    overflow: 'hidden',
    shadowColor: colors.primary,
    shadowOffset: { width: 0, height: 8 },
    shadowOpacity: 0.3,
    shadowRadius: 16,
    elevation: 10,
  },
  balanceLabel: { fontSize: 14, color: 'rgba(255,255,255,0.6)', marginBottom: 6 },
  balanceAmount: {
    fontSize: 38,
    fontWeight: '800',
    color: colors.white,
    letterSpacing: -0.5,
    marginBottom: 20,
  },
  ibanRow: { backgroundColor: 'rgba(255,255,255,0.1)', borderRadius: 12, padding: 12 },
  ibanLabel: { fontSize: 11, color: 'rgba(255,255,255,0.5)', letterSpacing: 1, marginBottom: 2 },
  ibanValue: { fontSize: 13, color: colors.white, fontWeight: '600', letterSpacing: 0.5 },
  cardShine1: {
    position: 'absolute', width: 180, height: 180, borderRadius: 90,
    backgroundColor: 'rgba(255,255,255,0.04)', top: -60, right: -40,
  },
  cardShine2: {
    position: 'absolute', width: 100, height: 100, borderRadius: 50,
    backgroundColor: 'rgba(255,255,255,0.06)', bottom: -20, right: 60,
  },
  quickActionsRow: {
    flexDirection: 'row', justifyContent: 'space-around',
    marginHorizontal: 20, marginBottom: 20,
  },
  quickAction: { alignItems: 'center' },
  quickActionIcon: {
    width: 54, height: 54, borderRadius: 16, backgroundColor: colors.white,
    alignItems: 'center', justifyContent: 'center', marginBottom: 6,
    shadowColor: '#000', shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.07, shadowRadius: 6, elevation: 3,
  },
  quickActionIconText: { fontSize: 22, color: colors.primary },
  quickActionLabel: { fontSize: 12, color: colors.textSecondary, fontWeight: '600' },
  sectionCard: {
    backgroundColor: colors.white, marginHorizontal: 20, borderRadius: 20,
    paddingHorizontal: 20, marginBottom: 16,
    shadowColor: '#000', shadowOffset: { width: 0, height: 2 },
    shadowOpacity: 0.05, shadowRadius: 8, elevation: 2,
  },
  sectionTitle: {
    fontSize: 16, fontWeight: '700', color: colors.primary,
    paddingTop: 20, paddingBottom: 12,
    borderBottomWidth: 1, borderBottomColor: colors.border, marginBottom: 4,
  },
  txLoading: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingVertical: 20 },
  txLoadingText: { fontSize: 14, color: colors.textSecondary },
  txEmpty: { fontSize: 14, color: colors.textSecondary, paddingVertical: 20 },
  txRow: {
    flexDirection: 'row', alignItems: 'center', paddingVertical: 14,
    borderBottomWidth: 1, borderBottomColor: colors.border,
  },
  txRowLast: { borderBottomWidth: 0 },
  txDot: { width: 10, height: 10, borderRadius: 5, marginRight: 12 },
  txDotCredit: { backgroundColor: colors.credit },
  txDotDebit: { backgroundColor: '#F87171' },
  txInfo: { flex: 1 },
  txLabel: { fontSize: 14, fontWeight: '600', color: colors.primary },
  txDate: { fontSize: 12, color: colors.textSecondary, marginTop: 2 },
  txAmount: { fontSize: 14, fontWeight: '700' },
  txAmountCredit: { color: colors.credit },
  txAmountDebit: { color: colors.debit },
  bottomPad: { height: 20 },
});

const rowStyles = StyleSheet.create({
  wrapper: { flexDirection: 'row', justifyContent: 'space-between', paddingVertical: 14 },
  border: { borderBottomWidth: 1, borderBottomColor: colors.border },
  label: { fontSize: 14, color: colors.textSecondary },
  value: { fontSize: 14, fontWeight: '600', color: colors.primary },
});
