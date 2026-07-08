"use client";

import { useEffect, useState } from "react";

export default function Nav() {
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 24);
    window.addEventListener("scroll", onScroll, { passive: true });
    onScroll();
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  return (
    <nav className={`nav${scrolled ? " is-scrolled" : ""}`}>
      <div className="nav-pill">
        <a className="logo" href="#top">
          <span className="logo-mark" />
          Meridian
        </a>
        <div className="nav-links">
          <a href="#top">Home</a>
          <a href="#how">How it works</a>
          <a href="#features">Features</a>
          <a href="#pricing">Pricing</a>
        </div>
        <div className="nav-right">
          <a className="nav-login" href="#">Login</a>
          <a className="btn btn-dark" href="#start">Get started <span className="arr">→</span></a>
        </div>
      </div>
    </nav>
  );
}
