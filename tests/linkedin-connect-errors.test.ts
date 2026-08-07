import { describe, expect, test } from "bun:test";
import {
  isCallbackUrlReachable,
  isLinkedInConnectErrorCode,
  linkedInConnectErrorMessage,
} from "../src/lib/linkedin-connect-errors";

describe("callback URL reachability", () => {
  test("loopback and private hosts are not reachable by Unipile", () => {
    for (const url of [
      "http://localhost:3001/api/connect/callback",
      "http://127.0.0.1:3001/api/connect/callback",
      "http://[::1]:3001/api/connect/callback",
      "http://0.0.0.0:3001/api/connect/callback",
      "http://app.localhost:3000/api/connect/callback",
      "http://10.0.0.5/api/connect/callback",
      "http://192.168.1.20/api/connect/callback",
      "http://172.16.4.4/api/connect/callback",
      "http://my-box/api/connect/callback",
    ]) {
      expect(isCallbackUrlReachable(url)).toBe(false);
    }
  });

  test("public URLs are reachable", () => {
    for (const url of [
      "https://scout.example.com/api/connect/callback",
      "https://a1b2.ngrok-free.app/api/connect/callback",
      "http://203.0.113.10/api/connect/callback",
    ]) {
      expect(isCallbackUrlReachable(url)).toBe(true);
    }
  });

  test("malformed or non-HTTP URLs are not reachable", () => {
    for (const url of ["", "not a url", "ftp://example.com/x", "javascript:alert(1)"]) {
      expect(isCallbackUrlReachable(url)).toBe(false);
    }
  });
});

describe("connect error messages", () => {
  test("each known code has its own actionable message", () => {
    const codes = [
      "not_configured",
      "credentials_rejected",
      "unreachable_callback",
      "unknown",
    ] as const;
    const seen = new Set<string>();
    for (const code of codes) {
      expect(isLinkedInConnectErrorCode(code)).toBe(true);
      const message = linkedInConnectErrorMessage(code);
      expect(message.length).toBeGreaterThan(0);
      seen.add(message);
    }
    expect(seen.size).toBe(codes.length);
  });

  test("unknown or legacy codes fall back without throwing", () => {
    // The old route emitted `?error=1`; it must still render something sane.
    expect(linkedInConnectErrorMessage("1")).toBe(linkedInConnectErrorMessage("unknown"));
    expect(linkedInConnectErrorMessage(undefined)).toBe(linkedInConnectErrorMessage("unknown"));
    expect(isLinkedInConnectErrorCode("1")).toBe(false);
  });

  test("credential rejection names the credential, not the network", () => {
    // The symptom users hit was a 401 from a rotated/lapsed key while the UI
    // said "Connection failed. Please try again." — retrying never helps.
    const message = linkedInConnectErrorMessage("credentials_rejected");
    expect(message).toContain("UNIPILE_API_KEY");
    expect(message).not.toContain("try again");
  });
});
