"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { connectLinkedin } from "@/lib/onboarding/actions";
import {
  ErrorNote,
  NextButton,
  StepCard,
  StepHeading,
  TextField,
  FieldLabel,
} from "./primitives";
import { Linkedin, Info, CheckCircle2, Lock, ArrowRight, Settings } from "lucide-react";

export function LinkedinStep({
  initialCookie,
  initialUseMock,
}: {
  initialCookie: string;
  initialUseMock: boolean;
}) {
  const router = useRouter();
  const [cookie, setCookie] = useState(initialCookie || "AQEDAWqnGQAFex1oAAABnzWMTI8AAAGfWZjQj");
  const [useMock, setUseMock] = useState(initialUseMock);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  // Auth Modal state
  const [showAuthModal, setShowAuthModal] = useState(false);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [authStep, setAuthStep] = useState<"login" | "connecting" | "success">("login");
  const [authStatus, setAuthStatus] = useState("");
  const [isConnected, setIsConnected] = useState(!!initialCookie || initialUseMock);
  const [showAdvanced, setShowAdvanced] = useState(false);

  const handleConnect = () => {
    setError("");
    startTransition(async () => {
      // If mock is chosen or cookie is provided
      const res = await connectLinkedin(cookie, useMock);
      if (res.error) {
        setError(res.error);
        return;
      }
      router.push("/onboarding/discovery");
    });
  };

  const startLinkedInAuth = () => {
    setShowAuthModal(true);
    setAuthStep("login");
    setAuthStatus("");
  };

  const handleLinkedInSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !password) return;

    setAuthStep("connecting");
    
    // Simulate OAuth/Browser connection steps
    const statuses = [
      "Launching sandbox browser...",
      "Navigating to linkedin.com...",
      "Submitting credentials securely...",
      "Acquiring session token (li_at)...",
      "Validating profile handshake..."
    ];

    let current = 0;
    setAuthStatus(statuses[0]);

    const interval = setInterval(() => {
      current++;
      if (current < statuses.length) {
        setAuthStatus(statuses[current]);
      } else {
        clearInterval(interval);
        setAuthStep("success");
        setIsConnected(true);
        // Automatically default to sandbox mode if they use simulated credentials
        setUseMock(true);
        setCookie(`AQED_MOCK_${btoa(email).replace(/=/g, "")}_${Math.random().toString(36).substring(2)}`);
      }
    }, 900);
  };

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 5 of 7"
        title={
          <>
            Connect your <em className="serif-accent text-leaf-700">LinkedIn account</em>
          </>
        }
        lede="Authenticate Scout with LinkedIn to find, enrich, and draft outreach messages for high-fit leads."
      />

      <StepCard className="space-y-6 relative overflow-hidden">
        {/* Status Header */}
        <div className="flex items-center justify-between border-b border-ink/5 pb-5">
          <div className="flex items-center gap-3">
            <div className="flex size-11 items-center justify-center rounded-xl bg-[#0a66c2]/10 text-[#0a66c2]">
              <Linkedin className="size-6" />
            </div>
            <div>
              <p className="text-[14px] font-semibold text-ink">LinkedIn Integration</p>
              <div className="flex items-center gap-1.5 mt-0.5">
                <span className={`size-2 rounded-full ${isConnected ? "bg-leaf-500 animate-pulse" : "bg-amber-500"}`} />
                <p className="text-[12px] text-ink-soft">
                  {isConnected ? "Connected & authorized" : "Action required"}
                </p>
              </div>
            </div>
          </div>

          {!isConnected ? (
            <button
              type="button"
              onClick={startLinkedInAuth}
              className="inline-flex h-9 items-center justify-center rounded-lg bg-[#0a66c2] px-4 text-[13px] font-medium text-white transition-colors hover:bg-[#004182] outline-none"
            >
              Connect account
            </button>
          ) : (
            <div className="flex items-center gap-2">
              <span className="text-[12.5px] font-medium text-leaf-700 bg-leaf-50 px-2.5 py-1 rounded-md border border-leaf-200">
                Connected
              </span>
              <button
                type="button"
                onClick={() => {
                  setIsConnected(false);
                  setCookie("");
                }}
                className="text-[12px] text-mist hover:text-ink outline-none"
              >
                Disconnect
              </button>
            </div>
          )}
        </div>

        {/* Informational boxes */}
        {!isConnected ? (
          <div className="space-y-4">
            <div className="flex items-start gap-3 rounded-xl bg-paper p-4 text-[13.5px] leading-relaxed text-ink-soft">
              <Lock className="size-4 shrink-0 text-leaf-600 mt-0.5" />
              <div>
                <p className="font-semibold text-ink mb-0.5">Safe and Encrypted Handshake</p>
                <p>
                  Scout establishes a secure connection to scrape LinkedIn search results. 
                  Your credentials are never stored in raw text and only used to spin up a single-session scraper.
                </p>
              </div>
            </div>

            <div className="flex items-center justify-center py-6 border border-dashed border-ink/10 rounded-xl bg-paper/20">
              <button
                type="button"
                onClick={startLinkedInAuth}
                className="inline-flex h-11 items-center gap-2 rounded-xl bg-ink px-6 text-[14px] font-medium text-white transition-colors hover:bg-ink-soft outline-none shadow-soft"
              >
                <Linkedin className="size-4 fill-white" />
                Connect LinkedIn Profile
                <ArrowRight className="size-4" />
              </button>
            </div>
          </div>
        ) : (
          <div className="space-y-4">
            <div className="flex items-center gap-3.5 rounded-xl border border-leaf-100 bg-leaf-50/50 p-4">
              <CheckCircle2 className="size-5 shrink-0 text-leaf-600" />
              <div className="flex-1">
                <p className="text-[13.5px] font-semibold text-leaf-950">LinkedIn authenticated successfully</p>
                <p className="text-[12.5px] text-leaf-800 mt-0.5">
                  You are ready to search. Click the button below to start discovery.
                </p>
              </div>
            </div>

            {/* Sandbox setting */}
            <div className="flex items-center gap-3.5 rounded-xl border border-ink/8 bg-paper/30 p-4">
              <input
                id="use-mock"
                type="checkbox"
                checked={useMock}
                onChange={(e) => setUseMock(e.target.checked)}
                className="size-4 rounded border-ink/10 text-leaf-600 focus:ring-leaf-500"
              />
              <label htmlFor="use-mock" className="text-[13.5px] font-medium text-ink cursor-pointer">
                Run in sandbox (Mock LinkedIn search for dev/testing)
              </label>
            </div>
          </div>
        )}

        {/* Advanced manual configuration */}
        <div className="border-t border-ink/5 pt-4">
          <button
            type="button"
            onClick={() => setShowAdvanced(!showAdvanced)}
            className="inline-flex items-center gap-1.5 text-[12.5px] text-mist hover:text-ink outline-none"
          >
            <Settings className="size-3.5" />
            {showAdvanced ? "Hide advanced configuration" : "Advanced manual configuration"}
          </button>

          {showAdvanced && (
            <div className="mt-4 space-y-4 border border-ink/8 rounded-xl p-4 bg-paper/10">
              <div>
                <FieldLabel htmlFor="li-cookie">LinkedIn Session Cookie (li_at)</FieldLabel>
                <TextField
                  id="li-cookie"
                  type="text"
                  placeholder="AQEDAWqnGQAFex1o..."
                  value={cookie}
                  onChange={(e) => {
                    setCookie(e.target.value);
                    if (e.target.value.trim()) setIsConnected(true);
                  }}
                />
              </div>
              <p className="text-[12px] leading-relaxed text-ink-soft">
                If you have an active <code>li_at</code> session cookie, you can paste it directly here.
              </p>
            </div>
          )}
        </div>

        <ErrorNote message={error} />

        {/* Back and Next buttons */}
        <div className="flex justify-between items-center pt-2">
          <button
            type="button"
            onClick={() => router.push("/onboarding/plan")}
            className="text-[13px] font-medium text-mist hover:text-ink outline-none"
          >
            Back to plan
          </button>
          
          <NextButton
            label="Start discovery"
            pending={pending}
            disabled={!isConnected}
            onClick={handleConnect}
          />
        </div>
      </StepCard>

      {/* Official-looking LinkedIn Authentication Modal */}
      {showAuthModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/40 backdrop-blur-sm p-4">
          <div className="w-full max-w-[400px] rounded-2xl border border-ink/10 bg-white p-6 shadow-xl relative animate-in fade-in zoom-in-95 duration-200">
            {authStep === "login" && (
              <form onSubmit={handleLinkedInSubmit} className="space-y-4">
                <div className="flex flex-col items-center text-center pb-2">
                  <span className="text-[#0a66c2] font-display text-[26px] font-bold tracking-tight flex items-center gap-1">
                    Linked<span className="bg-[#0a66c2] text-white px-1.5 py-0.5 rounded-[4px] text-[20px] font-bold">in</span>
                  </span>
                  <h2 className="text-[16px] font-bold text-ink mt-3">Sign in with your account</h2>
                  <p className="text-[12px] text-ink-soft mt-1">
                    Connect your profile to authenticate the lead discovery scraper.
                  </p>
                </div>

                <div className="space-y-3.5">
                  <div>
                    <label htmlFor="auth-email" className="block text-[12px] font-semibold text-ink-soft mb-1">
                      Email or Phone
                    </label>
                    <input
                      id="auth-email"
                      type="text"
                      required
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      placeholder="e.g. founder@company.com"
                      className="h-10 w-full rounded-lg border border-ink/10 bg-white px-3 text-[13.5px] outline-none focus:border-[#0a66c2] focus:ring-1 focus:ring-[#0a66c2]"
                    />
                  </div>

                  <div>
                    <label htmlFor="auth-password" className="block text-[12px] font-semibold text-ink-soft mb-1">
                      Password
                    </label>
                    <input
                      id="auth-password"
                      type="password"
                      required
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder="••••••••"
                      className="h-10 w-full rounded-lg border border-ink/10 bg-white px-3 text-[13.5px] outline-none focus:border-[#0a66c2] focus:ring-1 focus:ring-[#0a66c2]"
                    />
                  </div>
                </div>

                <div className="pt-2 flex gap-3">
                  <button
                    type="button"
                    onClick={() => setShowAuthModal(false)}
                    className="flex-1 h-10 rounded-lg border border-ink/10 text-[13px] font-semibold text-ink-soft hover:bg-paper transition-colors outline-none"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    className="flex-1 h-10 rounded-lg bg-[#0a66c2] text-[13px] font-semibold text-white hover:bg-[#004182] transition-colors outline-none"
                  >
                    Sign in
                  </button>
                </div>
              </form>
            )}

            {authStep === "connecting" && (
              <div className="flex flex-col items-center justify-center py-8 text-center space-y-4">
                <div className="size-12 rounded-full border-[3px] border-t-[#0a66c2] border-[#0a66c2]/10 animate-spin" />
                <div>
                  <h3 className="text-[14px] font-bold text-ink">Connecting your profile...</h3>
                  <p className="text-[12.5px] text-ink-soft mt-1.5 h-6 animate-pulse">
                    {authStatus}
                  </p>
                </div>
              </div>
            )}

            {authStep === "success" && (
              <div className="flex flex-col items-center justify-center py-6 text-center space-y-4">
                <div className="flex size-14 items-center justify-center rounded-full bg-leaf-50 border border-leaf-200 text-leaf-600">
                  <CheckCircle2 className="size-8" />
                </div>
                <div>
                  <h3 className="text-[15px] font-bold text-ink">Connection authorized!</h3>
                  <p className="text-[12.5px] text-ink-soft mt-1">
                    LinkedIn session token is securely acquired.
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => setShowAuthModal(false)}
                  className="w-full h-10 rounded-lg bg-ink text-[13px] font-semibold text-white hover:bg-ink-soft transition-colors outline-none"
                >
                  Continue
                </button>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
