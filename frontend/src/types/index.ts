export type RootStackParamList = {
  Welcome: undefined;
  PhoneNumber: undefined;
  Verification: { phone: string };
  PersonalDetails: { phone: string; token: string };
  Balance: undefined;
};
