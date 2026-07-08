import Reveal from "./Reveal";

const check = (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round"><path d="M20 6 9 17l-5-5" /></svg>
);

/* Each feature is a full-width alternating row with a live, animated stage —
   deliberately not a uniform card grid. */
const ROWS = [
  {
    n: 1,
    tag: "Understands you",
    title: "It learns your business",
    desc: "No forms, no lists, no setup. One link — it reads your site and understands exactly what you sell and who buys it.",
    bullets: ["Reads your site in seconds", "Infers your ideal buyer"],
    stage: (
      <div className="st-parse">
        <div className="st-urlbar">
          <svg className="g" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3c3 3.6 3 14.4 0 18-3-3.6-3-14.4 0-18z" /></svg>
          https://yourcompany.com<span className="cursor" />
        </div>
        <div className="st-line"><span className="nm">Sells</span><span className="vl">Workflow software</span></div>
        <div className="st-line"><span className="nm">Buyers</span><span className="vl">Ops leads</span></div>
        <div className="st-line"><span className="nm">Sweet spot</span><span className="vl">10–200 people</span></div>
      </div>
    ),
  },
  {
    n: 2,
    tag: "Precision targeting",
    title: "It finds the right fit",
    desc: "Not a thousand rows to wade through — only the companies that actually match, each one scored and ranked by fit.",
    bullets: ["Scored, not scraped", "Ranked so the best rise first"],
    stage: (
      <div>
        <div className="st-bars">
          <i style={{ height: "58%" }} /><i style={{ height: "72%" }} /><i style={{ height: "64%" }} /><i className="hot" style={{ height: "96%" }} /><i style={{ height: "80%" }} /><i style={{ height: "70%" }} />
        </div>
        <div className="st-cap"><span>128 matched</span><span>ranked by fit →</span></div>
      </div>
    ),
  },
  {
    n: 3,
    tag: "Live intent",
    title: "It spots buying signals",
    desc: "Hiring, funding, tool changes, leadership moves — the live moments that mean a company is ready to talk right now.",
    bullets: ["Watches for intent, not just fit", "Surfaces the timing that matters"],
    stage: (
      <div className="st-tags">
        <span className="st-tag"><span className="pd" />Hiring a Head of Growth</span>
        <span className="st-tag"><span className="pd" />Switched CRM</span>
        <span className="st-tag"><span className="pd" />New VP joined</span>
        <span className="st-tag"><span className="pd" />Raised a round</span>
        <span className="st-tag"><span className="pd" />Outgrew spreadsheets</span>
      </div>
    ),
  },
  {
    n: 4,
    tag: "Full transparency",
    title: "Every claim has a receipt",
    desc: "Each company is researched with the source kept for every fact. If it can’t be traced, it never gets shown to you.",
    bullets: ["A source behind every claim", "No traceable evidence, no mention"],
    stage: (
      <div className="st-evi">
        <div className="row"><span className="t">Hiring first sales rep</span><span style={{ display: "flex", alignItems: "center", gap: 10 }}><span className="src">careers</span><span className="ck">{check}</span></span></div>
        <div className="row"><span className="t">Runs two tools you plug into</span><span style={{ display: "flex", alignItems: "center", gap: 10 }}><span className="src">stack</span><span className="ck">{check}</span></span></div>
        <div className="row"><span className="t">Founder posted about GTM</span><span style={{ display: "flex", alignItems: "center", gap: 10 }}><span className="src">post</span><span className="ck">{check}</span></span></div>
      </div>
    ),
  },
  {
    n: 5,
    tag: "Buying committee",
    title: "The right people surface",
    desc: "It maps who actually makes the call — the full buying committee, not just a single generic contact.",
    bullets: ["The whole committee, mapped", "Who to reach, and why"],
    stage: (
      <div className="st-people">
        <div className="st-person"><span className="av">PS</span><span className="pi"><div className="pn">Priya Shah</div><div className="pr">Sets the budget</div></span><span className="role">CEO</span></div>
        <div className="st-person"><span className="av">MR</span><span className="pi"><div className="pn">Marco Ruiz</div><div className="pr">Owns the decision</div></span><span className="role">VP Mktg</span></div>
        <div className="st-person"><span className="av">DK</span><span className="pi"><div className="pn">Dana Kim</div><div className="pr">Champions the tool</div></span><span className="role">Ops Lead</span></div>
      </div>
    ),
  },
  {
    n: 6,
    tag: "Full control",
    title: "You stay in control",
    desc: "Personalized drafts wait in your queue. Read, edit, approve — nothing ever leaves without your explicit yes.",
    bullets: ["Written for each company", "Nothing sends without your yes"],
    stage: (
      <div className="st-draft">
        <div className="to">To <b>Sam · Northwind Labs</b></div>
        <div className="body">Hi Sam — saw you’re building out sales. Since you already run the tools we plug into, thought this was worth a look<span className="caret" /></div>
        <div className="st-approve">
          <button className="ok">Approve &amp; send</button>
          <button className="edit">Edit</button>
        </div>
      </div>
    ),
  },
];

export default function Features() {
  return (
    <section className="showcase" id="features">
      <div className="wrap">
        <div className="sec-head">
          <Reveal><span className="eyebrow"><span className="sq" />What it does</span></Reveal>
          <Reveal delay={0.06}><h2>Everything you need to <span className="serif-i">win the next deal</span>.</h2></Reveal>
          <Reveal delay={0.12}><p className="sub">From a raw link to a ready-to-send message — the busywork of outbound, handled.</p></Reveal>
        </div>

        <div className="show-rows">
          {ROWS.map((r) => (
            <Reveal key={r.n} className="show-row" y={40}>
              <div className="show-copy">
                <span className="kicker"><span className="n">{String(r.n).padStart(2, "0")}</span>{r.tag}</span>
                <h3>{r.title}</h3>
                <p>{r.desc}</p>
                <div className="bul">
                  {r.bullets.map((b) => (
                    <span key={b}>{check}{b}</span>
                  ))}
                </div>
              </div>
              <div className="show-stage">
                <span className="scan" aria-hidden="true" />
                {r.stage}
              </div>
            </Reveal>
          ))}
        </div>
      </div>
    </section>
  );
}
