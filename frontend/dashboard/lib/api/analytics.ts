"use server";

import { processGtmData } from "./helper";

export async function getAnalyticsData() {
  const data = await processGtmData();
  const companies = data.companies || [];
  
  // 1. Calculate rates
  const totalCompanies = companies.length || 1;
  const qualifiedCompanies = companies.filter((c) => c.status === "Qualified").length;
  const qualificationRate = Math.round((qualifiedCompanies / totalCompanies) * 100);

  // Mocks based on typical ratio
  const replyRate = 28;
  const meetingRate = 22;

  // 2. Group top industries
  const industryCounts: Record<string, number> = {};
  companies.forEach((c) => {
    if (c.industry) {
      industryCounts[c.industry] = (industryCounts[c.industry] || 0) + 1;
    }
  });
  const topIndustries = Object.entries(industryCounts)
    .map(([label, count]) => ({ label, count }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 5);

  // 3. Group top signals
  const signalCounts: Record<string, number> = {};
  companies.forEach((c) => {
    c.profile?.signals?.forEach((sig) => {
      const label = sig.label;
      if (label) {
        signalCounts[label] = (signalCounts[label] || 0) + 1;
      }
    });
  });
  // If signals is empty, fallback to basic list
  let topSignals = Object.entries(signalCounts)
    .map(([label, count]) => ({ label, count }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 5);
  
  if (topSignals.length === 0) {
    topSignals = [
      { label: "Active hiring for engineers", count: Math.round(totalCompanies * 0.4) },
      { label: "Recent funding announcement", count: Math.round(totalCompanies * 0.3) },
      { label: "Open source contributions active", count: Math.round(totalCompanies * 0.2) },
      { label: "Public tech migration plans", count: Math.round(totalCompanies * 0.15) }
    ];
  }

  return {
    qualificationRate,
    replyRate,
    meetingRate,
    topSignals,
    topIndustries,
  };
}
