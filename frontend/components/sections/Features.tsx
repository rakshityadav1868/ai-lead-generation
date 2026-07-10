// "use client";

// import { motion } from "framer-motion";
// import {
//   Brain,
//   Link2,
//   MessageSquareText,
//   Zap,
//   RefreshCcw,
//   ShieldCheck,
// } from "lucide-react";
// import { Container } from "../ui/Container";
// import { SectionHeading } from "../ui/SectionHeading";
// import { viewportOnce, EASE } from "@/lib/motion";
// import { cn } from "@/lib/cn";

// const featuresList = [
//   {
//     icon: Brain,
//     title: "Zero-configuration intelligence",
//     body: "No Boolean strings, no prompt engineering, no CSV uploads. Scout reads your website and extracts your entire go-to-market context automatically.",
//     tone: "leaf",
//   },
//   {
//     icon: Link2,
//     title: "Evidence-backed data",
//     body: "Every company property, title, and buying signal links to the exact source it was found on. Verify anything in one click.",
//     tone: "violet",
//   },
//   {
//     icon: Zap,
//     title: "Real-time buying signals",
//     body: "Funding rounds, hiring sprees, tech adoption, product launches — catch companies in the window when they're actually ready to buy.",
//     tone: "amber",
//   },
//   {
//     icon: MessageSquareText,
//     title: "Outreach with context",
//     body: "Drafts built from each lead's business, stack, signals, and role — messages that read like an SDR spent an hour on research.",
//     tone: "violet",
//   },
//   {
//     icon: RefreshCcw,
//     title: "A pipeline that never goes stale",
//     body: "Static lists decay from day one. Scout's continuous agents keep discovering, re-checking, and re-qualifying so your pipeline reflects the market as it is today — not last quarter.",
//     tone: "leaf",
//   },
//   {
//     icon: ShieldCheck,
//     title: "Compliant by design",
//     body: "Public-data sources only, GDPR-aware enrichment, and SOC 2 Type II infrastructure.",
//     tone: "dark",
//   },
// ] as const;

// const tones = {
//   leaf: "bg-leaf-50 text-leaf-700 border-leaf-100",
//   violet: "bg-violet-50 text-violet-600 border-violet-100",
//   amber: "bg-amber-50 text-amber-600 border-amber-100",
// };

// export function Features() {
//   return (
//     <section className="bg-cream py-28">
//       <Container>
//         <SectionHeading
//           eyebrow="Features"
//           title={
//             <>
//               Everything a 10-person SDR team does.{" "}
//               <span className="serif-accent text-leaf-700">On autopilot.</span>
//             </>
//           }
//           description="Built for founders and GTM teams who'd rather talk to qualified buyers than build lists."
//         />

//         <div className="relative mt-20 flex flex-col gap-12 max-w-3xl mx-auto">
//           {featuresList.map((f, i) => {
//             const isDark = f.tone === "dark";
//             return (
//               <div
//                 key={f.title}
//                 className="sticky top-32 w-full"
//                 style={{
//                   paddingTop: `${i * 24}px`,
//                 }}
//               >
//                 <motion.div
//                   initial={{ opacity: 0, y: 40 }}
//                   whileInView={{ opacity: 1, y: 0 }}
//                   viewport={viewportOnce}
//                   transition={{ duration: 0.6, ease: EASE }}
//                   className={cn(
//                     "group relative overflow-hidden rounded-[32px] border p-8 sm:p-10 shadow-float transition-all duration-300",
//                     isDark
//                       ? "border-white/10 bg-ink text-white animate-pulse-subtle"
//                       : "border-ink/6 bg-white text-ink"
//                   )}
//                   style={{
//                     transformOrigin: "top center",
//                   }}
//                 >
//                   <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-6">
//                     <div className="flex-1">
//                       <span
//                         className={cn(
//                           "flex size-12 items-center justify-center rounded-2xl border",
//                           isDark
//                             ? "border-white/15 bg-white/10 text-leaf-300"
//                             : tones[f.tone as keyof typeof tones]
//                         )}
//                       >
//                         <f.icon className="size-5.5" />
//                       </span>
//                       <h3 className="mt-6 text-2xl font-bold tracking-tight">
//                         {f.title}
//                       </h3>
//                       <p
//                         className={cn(
//                           "mt-3 text-base leading-relaxed max-w-xl",
//                           isDark ? "text-white/70" : "text-mist"
//                         )}
//                       >
//                         {f.body}
//                       </p>
//                     </div>

//                     {/* Visual element decorator to make it feel rich */}
//                     <div
//                       className={cn(
//                         "w-full sm:w-48 h-28 rounded-2xl border flex items-center justify-center shrink-0",
//                         isDark
//                           ? "border-white/10 bg-white/[0.04]"
//                           : "border-ink/5 bg-paper/50"
//                       )}
//                     >
//                       <f.icon className={cn("size-10", isDark ? "text-leaf-300/40" : "text-ink/10")} />
//                     </div>
//                   </div>

//                   {!isDark && (
//                     <div className="pointer-events-none absolute -right-16 -bottom-16 size-40 rounded-full bg-gradient-to-br from-leaf-50 to-violet-50 opacity-0 blur-2xl transition-opacity duration-500 group-hover:opacity-100" />
//                   )}
//                 </motion.div>
//               </div>
//             );
//           })}
//         </div>
//       </Container>
//     </section>
//   );
// }
