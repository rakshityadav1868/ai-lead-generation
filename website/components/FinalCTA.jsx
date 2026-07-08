import Reveal from "./Reveal";
import WebsiteForm from "./WebsiteForm";

export default function FinalCTA() {
  return (
    <section className="cta" id="pricing">
      <div className="wrap">
        <Reveal className="cta-panel" y={40}>
          <span className="eyebrow"><span className="sq" />Start now</span>
          <h2>Your next customers are already out there.</h2>
          <p className="sub">See who’s ready to buy from you — with the evidence to prove it.</p>
          <WebsiteForm placeholder="Enter your website" label="Start discovering" />
          <div className="cta-note">Free to start · You approve every message</div>
        </Reveal>
      </div>
    </section>
  );
}
