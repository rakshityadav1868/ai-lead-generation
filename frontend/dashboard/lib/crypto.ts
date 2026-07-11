import crypto from "crypto";

const ALGORITHM = "aes-256-cbc";

// 32-byte key derived from ENCRYPTION_KEY environment variable.
// Uses a robust fallback for local development if not set.
const ENCRYPTION_KEY = process.env.ENCRYPTION_KEY
  ? crypto.scryptSync(process.env.ENCRYPTION_KEY, "scout-salt-key", 32)
  : Buffer.from("f4e3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b2a1f0e9d8c7b6a5f4e3", "hex");

/**
 * Encrypts a plain-text string to hex format with a unique IV prefix.
 */
export function encryptText(text: string): string {
  if (!text) return "";
  const iv = crypto.randomBytes(16);
  const cipher = crypto.createCipheriv(ALGORITHM, ENCRYPTION_KEY, iv);
  let encrypted = cipher.update(text, "utf8", "hex");
  encrypted += cipher.final("hex");
  return iv.toString("hex") + ":" + encrypted;
}

/**
 * Decrypts a hex-formatted encrypted string back to plain text.
 */
export function decryptText(text: string): string {
  if (!text || !text.includes(":")) return "";
  try {
    const parts = text.split(":");
    const iv = Buffer.from(parts.shift() || "", "hex");
    const encryptedText = Buffer.from(parts.join(":"), "hex");
    const decipher = crypto.createDecipheriv(ALGORITHM, ENCRYPTION_KEY, iv);
    let decrypted = decipher.update(encryptedText);
    decrypted = Buffer.concat([decrypted, decipher.final()]);
    return decrypted.toString("utf8");
  } catch (err) {
    console.error("[crypto] Decryption failed", err);
    return "";
  }
}
