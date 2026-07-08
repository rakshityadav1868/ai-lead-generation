"use client";

import { useState } from "react";

/** Shared website-input form with a brief loading state on submit. */
export default function WebsiteForm({
  placeholder = "https://yourcompany.com",
  label = "Find customers",
  onDone,
}) {
  const [loading, setLoading] = useState(false);

  function handleSubmit(e) {
    e.preventDefault();
    if (loading) return;
    setLoading(true);
    setTimeout(() => {
      setLoading(false);
      onDone && onDone();
    }, 1400);
  }

  return (
    <form className="hero-form" onSubmit={handleSubmit}>
      <svg className="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
        <circle cx="12" cy="12" r="9" />
        <path d="M3 12h18M12 3c3 3.6 3 14.4 0 18-3-3.6-3-14.4 0-18z" />
      </svg>
      <input type="url" placeholder={placeholder} aria-label="Your company website" />
      <button type="submit" className={`btn btn-grad${loading ? " loading" : ""}`}>
        <span className="lbl">{label}</span>
        <span className="spin" aria-hidden="true" />
      </button>
    </form>
  );
}
