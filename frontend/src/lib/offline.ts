// Offline support shared by the API client, auth and the offline banner.

export const OFFLINE_EVENT = "lifeos:offline-data";
export const NOTICE_EVENT = "lifeos:notice";

// Saved API responses live in this Cache Storage bucket (see public/sw.js).
const API_CACHE = "lifeos-api";

// clearOfflineData removes every saved API response. Called on sign-in and sign-out so one
// person's data is never shown to the next person using the device.
export async function clearOfflineData() {
  try {
    if (typeof caches !== "undefined") await caches.delete(API_CACHE);
  } catch {
    // Cache Storage can be unavailable (private mode); nothing was saved then.
  }
}

// reportSavedData tells the offline banner that the page is showing data saved at `savedAt`.
export function reportSavedData(savedAt: string | null) {
  window.dispatchEvent(new CustomEvent(OFFLINE_EVENT, { detail: savedAt }));
}

export function notice(message: string) {
  window.dispatchEvent(new CustomEvent(NOTICE_EVENT, { detail: message }));
}
