// "use client";

// import { useState } from "react";
// import { motion, AnimatePresence } from "framer-motion";
// import {
//   Radar,
//   Users,
//   BadgeCheck,
//   PenLine,
//   CheckCircle2,
//   XCircle,
//   Sparkles,
//   Linkedin,
//   MapPin,
//   Link2,
// } from "lucide-react";
// import { Container } from "../ui/Container";
// import { SectionHeading } from "../ui/SectionHeading";
// import { Reveal } from "../ui/Reveal";
// import { EASE } from "@/lib/motion";
// import { cn } from "@/lib/cn";

// const tabs = [
//   { id: "discovery", label: "Discovery", icon: Radar },
//   { id: "people", label: "People", icon: Users },
//   { id: "qualification", label: "Qualification", icon: BadgeCheck },
//   { id: "outreach", label: "AI Outreach", icon: PenLine },
// ] as const;

// type TabId = (typeof tabs)[number]["id"];

// function DiscoveryView() {
//   const rows = [
//     { name: "Northwind Labs", desc: "Developer analytics platform", signal: "Raised $12M Series A", evidence: "techcrunch.com", fit: 94, hue: "bg-violet-100 text-violet-600" },
//     { name: "Corely", desc: "Revenue operations suite", signal: "Hiring 4 SDRs", evidence: "linkedin.com/jobs", fit: 91, hue: "bg-leaf-100 text-leaf-700" },
//     { name: "Driftstack", desc: "Infrastructure monitoring", signal: "Adopted Snowflake", evidence: "driftstack.dev/blog", fit: 88, hue: "bg-amber-100 text-amber-600" },
//     { name: "Quantel", desc: "AI document processing", signal: "Migrating to AWS", evidence: "stackshare.io", fit: 90, hue: "bg-violet-100 text-violet-600" },
//   ];
//   return (
//     <div className="flex flex-col gap-2.5">
//       {rows.map((r, i) => (
//         <motion.div
//           key={r.name}
//           className="flex items-center gap-4 rounded-2xl border border-ink/6 bg-white px-5 py-3.5"
//           initial={{ opacity: 0, y: 12 }}
//           animate={{ opacity: 1, y: 0 }}
//           transition={{ duration: 0.45, ease: EASE, delay: i * 0.07 }}
//         >
//           <span className={cn("flex size-10 shrink-0 items-center justify-center rounded-xl text-sm font-bold", r.hue)}>
//             {r.name[0]}
//           </span>
//           <div className="min-w-0 flex-1">
//             <p className="text-sm font-semibold text-ink">{r.name}</p>
//             <p className="truncate text-xs text-mist">{r.desc}</p>
//           </div>
//           <div className="hidden flex-col items-end gap-1 sm:flex">
//             <span className="flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-1 text-[11px] font-medium text-amber-600">
//               <Sparkles className="size-3" /> {r.signal}
//             </span>
//             <span className="flex items-center gap-1 text-[11px] text-mist">
//               <Link2 className="size-3" /> {r.evidence}
//             </span>
//           </div>
//           <span className="rounded-full bg-leaf-50 px-3 py-1.5 text-xs font-bold text-leaf-700">
//             {r.fit}%
//           </span>
//         </motion.div>
//       ))}
//     </div>
//   );
// }

// function PeopleView() {
//   const people = [
//     { initials: "MK", name: "Maya Krishnan", role: "Chief Technology Officer", company: "Northwind Labs", loc: "Berlin, DE", match: "Matches persona: technical buyer, owns platform budget" },
//     { initials: "JR", name: "Jonas Reiter", role: "VP Engineering", company: "Corely", loc: "Austin, US", match: "Matches persona: leads 25-person eng org, hiring now" },
//     { initials: "AS", name: "Amara Sow", role: "Co-founder & CEO", company: "Driftstack", loc: "London, UK", match: "Matches persona: founder-led sales motion, seed stage" },
//   ];
//   return (
//     <div className="grid gap-2.5 sm:grid-cols-3">
//       {people.map((p, i) => (
//         <motion.div
//           key={p.name}
//           className="rounded-2xl border border-ink/6 bg-white p-5"
//           initial={{ opacity: 0, y: 12 }}
//           animate={{ opacity: 1, y: 0 }}
//           transition={{ duration: 0.45, ease: EASE, delay: i * 0.08 }}
//         >
//           <div className="flex items-center justify-between">
//             <span className="flex size-11 items-center justify-center rounded-full bg-gradient-to-br from-violet-200 to-violet-400 text-xs font-bold text-violet-800">
//               {p.initials}
//             </span>
//             <span className="flex size-7 items-center justify-center rounded-full bg-[#0a66c2]/10 text-[#0a66c2]">
//               <Linkedin className="size-3.5" />
//             </span>
//           </div>
//           <p className="mt-3 text-sm font-semibold text-ink">{p.name}</p>
//           <p className="text-xs text-mist">
//             {p.role} · {p.company}
//           </p>
//           <p className="mt-1 flex items-center gap-1 text-[11px] text-mist">
//             <MapPin className="size-3" /> {p.loc}
//           </p>
//           <p className="mt-3 rounded-xl bg-violet-50 px-3 py-2 text-[11px] leading-snug text-violet-800">
//             {p.match}
//           </p>
//         </motion.div>
//       ))}
//     </div>
//   );
// }

// function QualificationView() {
//   const items = [
//     { qualified: true, name: "Northwind Labs", reason: "Matches ICP: 11–50 employees, B2B SaaS, hiring React developers, raised Series A 3 weeks ago." },
//     { qualified: true, name: "Corely", reason: "Strong fit: revenue tooling buyer, expanding SDR team signals outbound investment." },
//     { qualified: false, name: "Vexel Systems", reason: "Disqualified: identified as a direct competitor in the same category." },
//     { qualified: false, name: "Old Harbor Corp", reason: "Disqualified: 2,000+ employees — outside your 11–50 target range." },
//   ];
//   return (
//     <div className="grid gap-2.5 sm:grid-cols-2">
//       {items.map((item, i) => (
//         <motion.div
//           key={item.name}
//           className={cn(
//             "rounded-2xl border p-5",
//             item.qualified
//               ? "border-leaf-200 bg-leaf-50/60"
//               : "border-ink/8 bg-white"
//           )}
//           initial={{ opacity: 0, y: 12 }}
//           animate={{ opacity: 1, y: 0 }}
//           transition={{ duration: 0.45, ease: EASE, delay: i * 0.07 }}
//         >
//           <div className="flex items-center gap-2">
//             {item.qualified ? (
//               <CheckCircle2 className="size-4 text-leaf-600" />
//             ) : (
//               <XCircle className="size-4 text-mist" />
//             )}
//             <span className="text-sm font-semibold text-ink">{item.name}</span>
//             <span
//               className={cn(
//                 "ml-auto rounded-full px-2.5 py-0.5 text-[10px] font-bold tracking-wide uppercase",
//                 item.qualified
//                   ? "bg-leaf-600 text-white"
//                   : "bg-ink/8 text-mist"
//               )}
//             >
//               {item.qualified ? "Qualified" : "Disqualified"}
//             </span>
//           </div>
//           <p className="mt-2.5 text-[13px] leading-relaxed text-ink-soft">
//             "{item.reason}"
//           </p>
//           <button className="mt-3 text-[11px] font-semibold text-violet-600 hover:text-violet-800">
//             Override decision →
//           </button>
//         </motion.div>
//       ))}
//     </div>
//   );
// }

// function OutreachView() {
//   return (
//     <motion.div
//       className="grid gap-2.5 lg:grid-cols-[1fr_260px]"
//       initial={{ opacity: 0, y: 12 }}
//       animate={{ opacity: 1, y: 0 }}
//       transition={{ duration: 0.45, ease: EASE }}
//     >
//       <div className="rounded-2xl border border-ink/6 bg-white p-6">
//         <div className="flex items-center gap-2 border-b border-ink/6 pb-3 text-xs text-mist">
//           <span className="font-semibold text-ink">To:</span> maya@northwind.io
//           <span className="ml-auto flex items-center gap-1 rounded-full bg-violet-50 px-2.5 py-1 font-semibold text-violet-600">
//             <Sparkles className="size-3" /> AI draft · v2
//           </span>
//         </div>
//         <div className="mt-4 space-y-3 text-[13.5px] leading-relaxed text-ink-soft">
//           <p>Hi Maya,</p>
//           <p>
//             Congrats on the Series A — saw the announcement on TechCrunch.
//             Scaling the platform team from 12 to 40 engineers usually means
//             manual prospecting is the first thing to break.
//           </p>
//           <p>
//             Noticed you're standardizing on{" "}
//             <mark className="rounded bg-amber-50 px-1 text-amber-600">
//               Kubernetes + Snowflake
//             </mark>{" "}
//             — Scout plugs into that stack and keeps your pipeline filling
//             itself while the team ships.
//           </p>
//           <p>Worth 15 minutes this week?</p>
//         </div>
//         <div className="mt-5 flex flex-wrap gap-2">
//           <span className="rounded-full bg-leaf-600 px-4 py-1.5 text-xs font-semibold text-white">
//             Approve & send
//           </span>
//           <span className="rounded-full border border-ink/10 px-4 py-1.5 text-xs font-medium text-mist">
//             Regenerate
//           </span>
//           <span className="rounded-full border border-ink/10 px-4 py-1.5 text-xs font-medium text-mist">
//             Edit
//           </span>
//         </div>
//       </div>
//       <div className="flex flex-col gap-2.5">
//         <div className="rounded-2xl border border-ink/6 bg-white p-4">
//           <p className="text-[11px] font-semibold tracking-wide text-mist uppercase">
//             Context used
//           </p>
//           <ul className="mt-2 space-y-1.5 text-[12px] text-ink-soft">
//             {["Series A · TechCrunch", "Tech stack · StackShare", "Hiring 12 engineers", "Role: CTO, technical buyer"].map((c) => (
//               <li key={c} className="flex items-center gap-1.5">
//                 <span className="size-1 rounded-full bg-violet-400" /> {c}
//               </li>
//             ))}
//           </ul>
//         </div>
//         <div className="rounded-2xl border border-leaf-200 bg-leaf-50 p-4">
//           <p className="text-[11px] font-semibold tracking-wide text-leaf-700 uppercase">
//             Tone check
//           </p>
//           <p className="mt-1.5 text-[12px] leading-snug text-leaf-900">
//             Sounds researched, not templated. Personalization score: 9.2/10
//           </p>
//         </div>
//       </div>
//     </motion.div>
//   );
// }

// const views: Record<TabId, () => React.ReactElement> = {
//   discovery: DiscoveryView,
//   people: PeopleView,
//   qualification: QualificationView,
//   outreach: OutreachView,
// };

// export function ProductPreview() {
//   const [active, setActive] = useState<TabId>("discovery");
//   const View = views[active];

//   return (
//     <section id="product" className="relative overflow-hidden bg-paper py-28">
//       <div className="dot-grid absolute inset-0 opacity-60" />
//       <Container className="relative">
//         <SectionHeading
//           eyebrow="Product"
//           eyebrowTone="violet"
//           title={
//             <>
//               See the engine{" "}
//               <span className="serif-accent text-violet-600">at work.</span>
//             </>
//           }
//           description="Every stage of the pipeline, live in one workspace. Click through the flow your leads travel."
//         />

//         <Reveal delay={2} className="mt-12">
//           <div className="mx-auto flex w-fit max-w-full flex-wrap justify-center gap-1 rounded-full border border-ink/8 bg-white p-1.5 shadow-soft">
//             {tabs.map((tab) => (
//               <button
//                 key={tab.id}
//                 onClick={() => setActive(tab.id)}
//                 className={cn(
//                   "relative flex cursor-pointer items-center gap-2 rounded-full px-4 py-2 text-sm font-medium transition-colors sm:px-5",
//                   active === tab.id ? "text-white" : "text-mist hover:text-ink"
//                 )}
//               >
//                 {active === tab.id && (
//                   <motion.span
//                     layoutId="tab-pill"
//                     className="absolute inset-0 rounded-full bg-ink"
//                     transition={{ duration: 0.45, ease: EASE }}
//                   />
//                 )}
//                 <tab.icon className="relative size-3.5" />
//                 <span className="relative">{tab.label}</span>
//               </button>
//             ))}
//           </div>
//         </Reveal>

//         <Reveal delay={3} className="mt-8">
//           <div className="rounded-[28px] border border-white/60 bg-white/60 p-3 shadow-lift backdrop-blur-md sm:p-4">
//             <div className="min-h-[340px] rounded-3xl bg-paper/60 p-3 sm:p-5">
//               <AnimatePresence mode="wait">
//                 <motion.div
//                   key={active}
//                   initial={{ opacity: 0 }}
//                   animate={{ opacity: 1 }}
//                   exit={{ opacity: 0 }}
//                   transition={{ duration: 0.25 }}
//                 >
//                   <View />
//                 </motion.div>
//               </AnimatePresence>
//             </div>
//           </div>
//         </Reveal>
//       </Container>
//     </section>
//   );
// }
