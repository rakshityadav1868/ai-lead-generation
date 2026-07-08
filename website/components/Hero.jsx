import WebsiteForm from "./WebsiteForm";

// Server component. All motion is CSS-driven (see globals.css) so the hero
// renders fully visible in SSR / no-JS and the entrance still plays on load.

const LEADS = [
  { logo: "NW", cls: "ll1", name: "Northwind Labs", meta: "SaaS · 11–50 · Remote", sig: "Hiring first sales rep", sigDot: "var(--pink)", fit: 92, w: "92%", stage: "Hot lead", stageCls: "stg-hot" },
  { logo: "HV", cls: "ll2", name: "Hovercraft Studio", meta: "Design tools · 51–200", sig: "Outgrew spreadsheets", sigDot: "var(--violet)", fit: 88, w: "88%", stage: "Qualified", stageCls: "stg-q" },
  { logo: "BR", cls: "ll3", name: "Brightrail", meta: "Logistics · 200–500", sig: "New ops lead joined", sigDot: "var(--green)", fit: 81, w: "81%", stage: "Qualified", stageCls: "stg-q" },
  { logo: "AC", cls: "ll4", name: "Acme Analytics", meta: "Software · 11–50 · Berlin", sig: "Migrating their stack", sigDot: "var(--amber)", fit: 76, w: "76%", stage: "Qualified", stageCls: "stg-q" },
];

export default function Hero() {
  return (
    <header className="hero" id="top">
      <div className="wrap">
        <div className="rv-load" style={{ animationDelay: "0s" }}>
          <span className="chip-badge">
            <span className="av"><span /><span /><span /></span>
            Built for founders &amp; lean sales teams
          </span>
        </div>

        <h1 className="rv-load" style={{ animationDelay: ".08s" }}>
          Meet the customers who are<br />
          <span className="grad-text">ready to buy</span> from you.
        </h1>

        <p className="sub rv-load" style={{ animationDelay: ".16s" }}>
          Paste your website. Meridian learns what you sell, finds the companies that fit and
          are showing real buying signals, researches each one — and drafts the outreach.
        </p>

        <div id="start" className="rv-load" style={{ animationDelay: ".24s" }}>
          <WebsiteForm placeholder="https://yourcompany.com" label="Find customers" />
        </div>

        <div className="hero-note rv-load" style={{ animationDelay: ".32s" }}>
          <span className="dot" /> Free to start · nothing is sent without your approval
        </div>
      </div>

      {/* ---- product preview that rises up from the bottom ---- */}
      <div className="wrap">
        <div className="preview">
          <div className="preview-glow" aria-hidden="true" />

          <div className="float-card fc-a" aria-hidden="true">
            <span className="fi" style={{ background: "var(--violet-soft)", color: "var(--violet)" }}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="M3 17l6-6 4 4 8-8M15 7h6v6" /></svg>
            </span>
            <div><div className="big">+37</div><div className="cap">new matches today</div></div>
          </div>

          <div className="float-card fc-b" aria-hidden="true">
            <span className="fi" style={{ background: "var(--pink-soft)", color: "var(--pink)" }}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M20 6 9 17l-5-5" /></svg>
            </span>
            <div><div className="big">Approved</div><div className="cap">by you, always</div></div>
          </div>

          <div className="board rise-board">
            <div className="board-top">
              <span className="board-dots"><i /><i /><i /></span>
              <div className="board-title">Your shortlist <span>· ranked by fit</span></div>
              <span className="board-pill"><span className="lp" /> Researching live</span>
            </div>

            <div className="board-body">
              <div className="board-main">
                <div className="board-h">
                  <h4>Companies ready to talk</h4>
                  <span className="count">4 of 128 shown</span>
                </div>

                {LEADS.map((l, i) => (
                  <div className="lead-row" key={l.name} style={{ animationDelay: `${0.7 + i * 0.12}s` }}>
                    <span className={`lead-logo ${l.cls}`}>{l.logo}</span>
                    <div className="lead-info">
                      <div className="lead-name">
                        {l.name}
                        <span className={`stage-tag ${l.stageCls}`}>{l.stage}</span>
                      </div>
                      <div className="lead-meta">{l.meta}</div>
                    </div>
                    <span className="sig-tag"><span className="d" style={{ background: l.sigDot }} />{l.sig}</span>
                    <div className="fit">
                      <span className="fit-num">{l.fit}</span>
                      <span className="fit-bar"><i style={{ width: l.w }} /></span>
                    </div>
                  </div>
                ))}
              </div>

              <div className="board-side">
                <div className="side-k">
                  <svg className="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M9 12h6m-6 4h4M7 3h7l5 5v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z" /></svg>
                  Why Northwind
                </div>
                <div className="mini-card">
                  <div className="evi"><div>&ldquo;Hiring our first sales rep to build outbound.&rdquo;</div><span className="src">careers</span></div>
                  <div className="evi"><div>Uses two tools you integrate with.</div><span className="src">stack</span></div>
                  <div className="evi"><div>Founder posted about scaling GTM.</div><span className="src">post</span></div>
                </div>

                <div className="side-k">
                  <svg className="ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="3" y="5" width="18" height="14" rx="2" /><path d="m3 7 9 6 9-6" /></svg>
                  Draft ready
                </div>
                <div className="mini-card">
                  <div className="draft-line">Hi Sam — saw you&rsquo;re building out sales. Since you already run the tools we plug into…</div>
                  <div className="approve">
                    <span className="a a-ok">Approve &amp; send</span>
                    <span className="a a-edit">Edit</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </header>
  );
}
