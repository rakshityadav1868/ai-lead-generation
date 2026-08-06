import { authOrSignedOut } from "@/lib/server/clerk-session";
import { redirect } from "next/navigation";
import AuthChoice from "../auth-choice";
import OnboardingHeader from "../onboarding-header";
import { createPageMetadata } from "../site-metadata";
import { isLocalMode } from "@/lib/runtime-mode";

export const metadata = createPageMetadata({
  title: "Sign Up - Scout",
  description: "Create an Scout account to start finding customers with AI-powered LinkedIn outreach.",
  path: "/signup",
  noIndex: true,
});

export default async function SignupPage({
  searchParams,
}: {
  searchParams: Promise<{ website?: string | string[] }>;
}) {
  // Self-hosted single-workspace has no multi-user signup — send them to login.
  if (isLocalMode()) {
    const params = await searchParams;
    const website = Array.isArray(params.website) ? params.website[0] : params.website;
    const login = website
      ? `/login?next=${encodeURIComponent(`/onboarding?website=${encodeURIComponent(website)}`)}`
      : "/login";
    redirect(login);
  }

  const { userId } = await authOrSignedOut();
  const params = await searchParams;
  const website = Array.isArray(params.website) ? params.website[0] : params.website;
  const postSignupUrl = website
    ? `/onboarding?website=${encodeURIComponent(website)}`
    : "/onboarding";

  if (userId) {
    redirect(postSignupUrl);
  }

  return (
    <>
      <OnboardingHeader />
      <AuthChoice
        primary="signup"
        initialWebsite={website || ""}
        signupReturnUrl={postSignupUrl}
      />
    </>
  );
}
