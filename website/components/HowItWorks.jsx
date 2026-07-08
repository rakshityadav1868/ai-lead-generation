import Reveal from "./Reveal";

const STEPS = [
  { n: 1, h: "Drop your link", p: "Paste your website. That’s the entire setup — no forms, no imports." },
  { n: 2, h: "It maps your buyer", p: "It shapes a precise picture of who should buy, straight from your site." },
  { n: 3, h: "It finds who’s in-market", p: "It searches for companies that match and are showing signs they’re ready." },
  { n: 4, h: "It researches each one", p: "Signals, context and people — checked, with the source kept for every claim." },
  { n: 5, h: "You approve, it reaches out", p: "Personalized drafts land in your queue. You approve — conversations begin." },
];

export default function HowItWorks() {
  return (
    <section className="how" id="how">
      <div className="wrap">
        <div className="sec-head">
          <Reveal><span className="eyebrow"><span className="sq" />How it works</span></Reveal>
          <Reveal delay={0.06}><h2>From one link to warm conversations.</h2></Reveal>
          <Reveal delay={0.12}><p className="sub">Five quiet steps run in the background. You only show up for the last one.</p></Reveal>
        </div>

        <div className="steps">
          {STEPS.map((s, i) => (
            <Reveal key={s.n} delay={i * 0.08} className="step">
              <span className="n">{s.n}</span>
              <h4>{s.h}</h4>
              <p>{s.p}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
