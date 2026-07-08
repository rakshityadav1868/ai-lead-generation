import Reveal from "./Reveal";

const check = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"><path d="M20 6 9 17l-5-5" /></svg>
);

export default function TrustStrip() {
  return (
    <section className="trust">
      <div className="wrap">
        <Reveal className="trust-inner">
          <span className="lead">Built for teams who value signal over noise.</span>
          <span className="tp">{check} Evidence behind every claim</span>
          <span className="tp">{check} Quality over volume</span>
          <span className="tp">{check} You approve every message</span>
        </Reveal>
      </div>
    </section>
  );
}
