// Deletes the local workspace's saved product profile so /onboarding lands
// back on step 1 (website input) instead of step 2+.
// Usage: node scripts/reset-onboarding.js
const fs = require("fs");
const path = require("path");
const { initializeApp, cert } = require("firebase-admin/app");
const { getFirestore } = require("firebase-admin/firestore");

const envPath = path.join(__dirname, "..", ".env");
const env = {};
for (const line of fs.readFileSync(envPath, "utf8").split("\n")) {
  const m = line.match(/^([A-Za-z_][A-Za-z0-9_]*)=(.*)$/);
  if (!m) continue;
  let val = m[2];
  if (val.startsWith("'") && val.endsWith("'")) val = val.slice(1, -1);
  env[m[1]] = val;
}

initializeApp({
  credential: cert(JSON.parse(env.FIREBASE_SERVICE_ACCOUNT_KEY)),
  projectId: env.FIREBASE_PROJECT_ID,
});
const db = getFirestore();

(async () => {
  const snap = await db.collection("productProfiles").where("workspaceId", "==", "local").get();
  for (const doc of snap.docs) await doc.ref.delete();
  console.log(`Deleted ${snap.size} profile doc(s). Reload /onboarding to see step 1 again.`);
})();
