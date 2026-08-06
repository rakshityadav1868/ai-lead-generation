import { describe, expect, test } from "bun:test";
import {
  isLocalMode,
  isSelfHostedRuntime,
  isUnmeteredSelfHostedDeployment,
} from "../src/lib/runtime-mode";

/** Partial env fixtures: the helpers only read the keys named here. */
const env = (values: Record<string, string>) => values as unknown as NodeJS.ProcessEnv;

const CLERK = {
  NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY: "pk_test_x",
  CLERK_SECRET_KEY: "sk_test_x",
};

describe("auth mode vs deployment shape", () => {
  test("Clerk keys switch auth to hosted", () => {
    expect(isLocalMode(env({ RUN_LOCALLY: "TRUE" }))).toBe(true);
    expect(isLocalMode(env({ RUN_LOCALLY: "TRUE", ...CLERK }))).toBe(false);
  });

  test("Clerk keys do NOT stop a deployment being self-hosted", () => {
    // Regression: entitlementsFor keyed the billing bypass off isLocalMode, so
    // pasting Clerk keys into a self-hosted install (to get Google login) made
    // every workspace read as subscriptionActive:false. No workspace carries a
    // `billing` record on a self-hosted box, so the automation tick silently
    // skipped every agent — no error, no leads, nothing in the UI to explain it.
    expect(isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "TRUE", ...CLERK }))).toBe(true);
    expect(isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "TRUE" }))).toBe(true);
  });

  test("configured billing overrides a stale RUN_LOCALLY (fail-closed interlock)", () => {
    // .env.example ships RUN_LOCALLY=TRUE uncommented. An operator who copies it
    // and pastes Clerk + Whop keys would otherwise hand every workspace an
    // unlimited free plan while the billing routes still take money — silently.
    // A configured billing provider means someone else is metering this.
    expect(isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "TRUE", WHOP_API_KEY: "whop_x" }))).toBe(
      false,
    );
    expect(
      isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "TRUE", WHOP_API_KEY: "whop_x", ...CLERK })),
    ).toBe(false);
    // Blank/whitespace key is not "configured".
    expect(isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "TRUE", WHOP_API_KEY: "  " }))).toBe(true);
  });

  test("a genuinely hosted deployment is not self-hosted", () => {
    expect(isUnmeteredSelfHostedDeployment(env(CLERK))).toBe(false);
    expect(isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "false", ...CLERK }))).toBe(false);
    expect(isUnmeteredSelfHostedDeployment(env({}))).toBe(false);
  });

  test("send safety does not hinge on a billing key", () => {
    // isSelfHostedRuntime drives the dry-run default. Keying that off the
    // billing interlock would mean an operator who sets WHOP_API_KEY silently
    // loses their outreach kill-switch — a billing var must not arm sending.
    expect(isSelfHostedRuntime(env({ RUN_LOCALLY: "TRUE", WHOP_API_KEY: "whop_x" }))).toBe(true);
    expect(isUnmeteredSelfHostedDeployment(env({ RUN_LOCALLY: "TRUE", WHOP_API_KEY: "whop_x" }))).toBe(
      false,
    );
    expect(isSelfHostedRuntime(env({ RUN_LOCALLY: "TRUE", ...CLERK }))).toBe(true);
    expect(isSelfHostedRuntime(env(CLERK))).toBe(false);
  });
});
