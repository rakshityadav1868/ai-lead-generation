import Reveal from "./Reveal";

const ICONS = {
  learn: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3c3 3.6 3 14.4 0 18-3-3.6-3-14.4 0-18z" /></svg>
  ),
  match: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="12" r="9" /><circle cx="12" cy="12" r="3.5" /></svg>
  ),
  signal: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="M13 2 4 14h6l-1 8 9-12h-6l1-8z" /></svg>
  ),
  research: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M9 12h6m-6 4h4M7 3h7l5 5v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z" /></svg>
  ),
  people: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="9" cy="8" r="3.2" /><path d="M2.5 20c.8-3.2 3.2-4.8 6.5-4.8s5.7 1.6 6.5 4.8M16 4.6a3.4 3.4 0 0 1 0 6.7" /></svg>
  ),
  approve: (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M12 3 4 6v6c0 5 3.4 8.4 8 9 4.6-.6 8-4 8-9V6l-8-3z" /><path d="m9 12 2 2 4-4" /></svg>
  ),
};

const FEATURES = [
  {
    icon: "learn",
    title: "It learns your business",
    desc: "No forms, no lists, no setup. One link — it reads your site and understands what you sell and who buys it.",
    mini: (
      <>
        <div className="m-row"><span className="nm">Sells</span><span className="m-pill">Workflow software</span></div>
        <div className="m-row"><span className="nm">Buyers</span><span className="m-pill">Ops leads</span></div>
        <div className="m-row"><span className="nm">Sweet spot</span><span className="m-pill">10–200</span></div>
      </>
    ),
  },
  {
    icon: "match",
    title: "It finds the right fit",
    desc: "Not a thousand rows to wade through — the companies that actually match, each one scored and ranked.",
    mini: (
      <div className="m-bars">
        <i style={{ height: "58%" }} /><i style={{ height: "82%" }} /><i style={{ height: "70%" }} /><i style={{ height: "94%" }} /><i style={{ height: "64%" }} /><i style={{ height: "88%" }} />
      </div>
    ),
  },
  {
    icon: "signal",
    title: "It spots buying signals",
    desc: "Hiring, funding, tool changes, leadership moves — the moments that mean a company is ready to talk.",
    mini: (
      <>
        <span className="m-tag">Hiring a Head of Growth</span>
        <span className="m-tag">Switched CRM</span>
        <span className="m-tag">New VP joined</span>
        <span className="m-tag">Raised a round</span>
      </>
    ),
  },
  {
    icon: "research",
    title: "Every claim has a receipt",
    desc: "Each company is researched with the source kept for every fact. If it can’t be traced, it isn’t shown to you.",
    mini: (
      <>
        <div className="m-row"><span className="nm">Growth hire</span><span className="m-pill">careers</span></div>
        <div className="m-row"><span className="nm">Stack change</span><span className="m-pill">post</span></div>
        <div className="m-row"><span className="nm">Decision maker</span><span className="m-pill">team</span></div>
      </>
    ),
  },
  {
    icon: "people",
    title: "The right people surface",
    desc: "It maps who actually makes the call — the buying committee, not just a generic contact.",
    mini: (
      <>
        <div className="m-row"><span className="nm">Priya S.</span><span className="m-pill">CEO</span></div>
        <div className="m-row"><span className="nm">Marco R.</span><span className="m-pill">VP Mktg</span></div>
      </>
    ),
  },
  {
    icon: "approve",
    title: "You stay in control",
    desc: "Personalized drafts wait in your queue. Read, edit, approve — nothing ever leaves without your yes.",
    mini: (
      <>
        <div className="m-approve" style={{ marginBottom: "6px" }}><span>Northwind · Sam</span><span className="ok">Approve</span></div>
        <div className="m-approve"><span>Hovercraft · Dana</span><span className="ok">Approve</span></div>
      </>
    ),
  },
];

export default function Features() {
  return (
    <section className="features" id="features">
      <div className="wrap">
        <div className="sec-head">
          <Reveal><span className="eyebrow"><span className="sq" />What it does</span></Reveal>
          <Reveal delay={0.06}><h2>Everything you need to <span className="serif-i">win the next deal</span>.</h2></Reveal>
          <Reveal delay={0.12}><p className="sub">From a raw link to a ready-to-send message — the busywork of outbound, handled.</p></Reveal>
        </div>

        <div className="feat-grid">
          {FEATURES.map((f, i) => (
            <Reveal key={f.title} delay={(i % 3) * 0.08} className="feat">
              <div className="mini">{f.mini}</div>
              <div className="ficon">{ICONS[f.icon]}</div>
              <h3>{f.title}</h3>
              <p>{f.desc}</p>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
