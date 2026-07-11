"use client";

// ResumeDiscoveryTrigger — mounted client-side when the dashboard URL
// contains ?resume=1. Immediately calls resumeDiscoveryIfNeeded() and
// shows the AgentStatusWidget with the returned job ID.
// This handles the "sign out mid-discovery, sign back in" flow.

import { useEffect, useState } from "react";
import { resumeDiscoveryIfNeeded } from "@/lib/onboarding/actions";
import { AgentStatusWidget } from "@/components/AgentStatusWidget";

export function ResumeDiscoveryTrigger() {
  const [jobId, setJobId] = useState<string | null>(null);
  const [tried, setTried] = useState(false);

  useEffect(() => {
    if (tried) return;
    setTried(true);
    resumeDiscoveryIfNeeded().then((res) => {
      if (res.job_id) setJobId(res.job_id);
    });
  }, [tried]);

  if (!jobId) return null;
  return <AgentStatusWidget jobId={jobId} />;
}
