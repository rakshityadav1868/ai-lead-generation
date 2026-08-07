import { describe, expect, test } from "bun:test";
import {
  isLoopbackOrigin,
  requirePublicOrigin,
  resolvePublicOrigin,
} from "../src/lib/public-origin";

const env = (values: Record<string, string>) => values as unknown as NodeJS.ProcessEnv;

describe("public origin resolution", () => {
  test("explicit configuration wins, in order", () => {
    expect(resolvePublicOrigin(env({ APP_BASE_URL: "https://app.example.com" }))).toBe(
      "https://app.example.com",
    );
    expect(
      resolvePublicOrigin(
        env({ APP_BASE_URL: "https://a.example.com", NEXT_PUBLIC_SITE_URL: "https://b.example.com" }),
      ),
    ).toBe("https://a.example.com");
    expect(resolvePublicOrigin(env({ NEXT_PUBLIC_SITE_URL: "https://b.example.com/" }))).toBe(
      "https://b.example.com",
    );
  });

  test("falls back to the Vercel deployment URL, preferring the stable domain", () => {
    // A Vercel deploy with nothing configured must not publish localhost.
    expect(resolvePublicOrigin(env({ VERCEL_URL: "scout-abc123.vercel.app" }))).toBe(
      "https://scout-abc123.vercel.app",
    );
    // VERCEL_URL is per-deployment; a webhook registered against it would point
    // at a deployment that later gets superseded.
    expect(
      resolvePublicOrigin(
        env({
          VERCEL_URL: "scout-abc123.vercel.app",
          VERCEL_PROJECT_PRODUCTION_URL: "scout.vercel.app",
        }),
      ),
    ).toBe("https://scout.vercel.app");
  });

  test("localhost only when nothing else is known", () => {
    expect(resolvePublicOrigin(env({}))).toBe("http://localhost:3000");
  });

  test("loopback detection covers the hosts a provider cannot reach", () => {
    for (const origin of [
      "http://localhost:3000",
      "http://127.0.0.1:3001",
      "http://[::1]:3000",
      "http://0.0.0.0:3000",
      "http://app.localhost:3000",
    ]) {
      expect(isLoopbackOrigin(origin)).toBe(true);
    }
    expect(isLoopbackOrigin("https://scout.example.com")).toBe(false);
  });

  test("production refuses to publish a localhost origin", () => {
    // Silently emitting localhost is how provider callbacks and canonical URLs
    // end up dead; fail loudly at the point of use instead.
    expect(() => requirePublicOrigin(env({ NODE_ENV: "production" }))).toThrow(
      /No public origin is configured/,
    );
    expect(
      requirePublicOrigin(env({ NODE_ENV: "production", VERCEL_URL: "scout.vercel.app" })),
    ).toBe("https://scout.vercel.app");
    // Development keeps working with no configuration at all.
    expect(requirePublicOrigin(env({ NODE_ENV: "development" }))).toBe("http://localhost:3000");
  });
});
