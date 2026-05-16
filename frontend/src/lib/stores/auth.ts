import { writable } from "svelte/store";
import {
  onAuthStateChanged,
  type User,
  signOut as firebaseSignOut,
} from "firebase/auth";
import { auth } from "$lib/firebase";

interface AuthState {
  user: User | null;
  loading: boolean;
}

const { subscribe, set } = writable<AuthState>({
  user: null,
  loading: true,
});

onAuthStateChanged(auth, (user) => {
  set({ user, loading: false });
});

/** Refreshes the ID token if it expires in less than 5 minutes. Returns the token. */
export async function refreshToken(): Promise<string> {
  const user = auth.currentUser;
  if (!user) throw new Error("not authenticated");

  const tokenResult = await user.getIdTokenResult();
  const expiresAt = new Date(tokenResult.expirationTime).getTime();
  const fiveMinutes = 5 * 60 * 1000;
  const forceRefresh = expiresAt - Date.now() < fiveMinutes;

  return user.getIdToken(forceRefresh);
}

export async function signOut(): Promise<void> {
  await firebaseSignOut(auth);
}

export const authStore = { subscribe };
