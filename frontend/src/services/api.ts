import { Platform } from 'react-native';
import { getTraceData } from '@sentry/core';

// Android emulator reaches the host machine via 10.0.2.2
const BASE_URL =
  Platform.OS === 'android'
    ? 'http://10.0.2.2:8080/api/v1'
    : 'http://localhost:8080/api/v1';

let authToken: string | null = null;

export const setAuthToken = (token: string): void => {
  authToken = token;
};

export const clearAuthToken = (): void => {
  authToken = null;
};

const headers = (withAuth = false): Record<string, string> => {
  const h: Record<string, string> = { 'Content-Type': 'application/json' };
  if (withAuth && authToken) {
    h['Authorization'] = `Bearer ${authToken}`;
  }
  // Manually propagate distributed tracing headers.
  // React Native's XHR bridge silently drops setRequestHeader calls from
  // Sentry's automatic instrumentation (XHR not in OPENED state yet).
  // Injecting here ensures the backend receives the correct sentry-trace
  // and baggage headers so all spans appear in the same trace.
  const traceHeaders = getTraceData();
  if (traceHeaders['sentry-trace']) {
    h['sentry-trace'] = traceHeaders['sentry-trace'];
  }
  if (traceHeaders['baggage']) {
    h['baggage'] = traceHeaders['baggage'];
  }
  return h;
};

const handleResponse = async <T>(res: Response): Promise<T> => {
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error ?? 'Unexpected error');
  }
  return data as T;
};

// ── Auth ──────────────────────────────────────────────────────────────────────

export interface SendOTPResponse {
  message: string;
  dev_otp: string;
}

export interface VerifyOTPResponse {
  token: string;
  registered: boolean;
  message: string;
}

export interface RegisterResponse {
  message: string;
  user: {
    id: string;
    phone: string;
    first_name: string;
    last_name: string;
    date_of_birth: string;
    email?: string;
  };
}

// ── Account ───────────────────────────────────────────────────────────────────

export interface BalanceResponse {
  user: {
    first_name: string;
    last_name: string;
    phone: string;
  };
  account: {
    id: string;
    balance: number;
    currency: string;
    iban: string;
    type: string;
  };
}

// ── Transactions ──────────────────────────────────────────────────────────────

export interface TransactionIdEntry {
  id: string;
}

export interface TransactionIdsResponse {
  transaction_ids: TransactionIdEntry[];
}

export interface Transaction {
  id: string;
  account_id: string;
  amount: number;
  description: string;
  category: string;
  date: string;
  type: 'credit' | 'debit';
}

export interface TransactionResponse {
  transaction: Transaction;
}

// ── API calls ─────────────────────────────────────────────────────────────────

export const api = {
  sendOTP: (phone: string) =>
    fetch(`${BASE_URL}/auth/send-otp`, {
      method: 'POST',
      headers: headers(),
      body: JSON.stringify({ phone }),
    }).then((r) => handleResponse<SendOTPResponse>(r)),

  verifyOTP: (phone: string, otp: string) =>
    fetch(`${BASE_URL}/auth/verify-otp`, {
      method: 'POST',
      headers: headers(),
      body: JSON.stringify({ phone, otp }),
    }).then((r) => handleResponse<VerifyOTPResponse>(r)),

  register: (data: {
    first_name: string;
    last_name: string;
    date_of_birth: string;
    email?: string;
  }) =>
    fetch(`${BASE_URL}/auth/register`, {
      method: 'POST',
      headers: headers(true),
      body: JSON.stringify(data),
    }).then((r) => handleResponse<RegisterResponse>(r)),

  getBalance: () =>
    fetch(`${BASE_URL}/account/balance`, {
      method: 'GET',
      headers: headers(true),
    }).then((r) => handleResponse<BalanceResponse>(r)),

  // Returns ONLY transaction IDs — callers must fetch each detail separately.
  // This is the intentional N+1 pattern: 1 call here + N calls to getTransaction.
  listTransactionIds: () =>
    fetch(`${BASE_URL}/account/transactions`, {
      method: 'GET',
      headers: headers(true),
    }).then((r) => handleResponse<TransactionIdsResponse>(r)),

  // Fetches full details for a single transaction by ID.
  // NOTE: Backed by a slow DB query (missing index — full table scan).
  getTransaction: (id: string) =>
    fetch(`${BASE_URL}/account/transactions/${id}`, {
      method: 'GET',
      headers: headers(true),
    }).then((r) => handleResponse<TransactionResponse>(r)),
};
