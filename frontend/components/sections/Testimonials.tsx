// "use client";

// import { motion } from "framer-motion";
// import { Container } from "../ui/Container";
// import { SectionHeading } from "../ui/SectionHeading";
// import { viewportOnce, EASE } from "@/lib/motion";

// const testimonials = [
//   {
//     quote:
//       "We replaced two data subscriptions and a part-time SDR with Scout. The first week it surfaced 40 companies we'd never heard of — 11 are now in our pipeline.",
//     name: "Elena Marsh",
//     role: "Co-founder, Northbeam",
//     initials: "EM",
//     hue: "from-leaf-200 to-leaf-400 text-leaf-900",
//     featured: true,
//   },
//   {
//     quote:
//       "The qualification reasoning is the killer feature. My team stopped arguing about lead quality because every decision comes with receipts.",
//     name: "David Okafor",
//     role: "VP Sales, Quantic",
//     initials: "DO",
//     hue: "from-violet-200 to-violet-400 text-violet-800",
//   },
//   {
//     quote:
//       "I turned on a Lead Agent before a two-week holiday. Came back to 63 qualified leads with drafts ready. Honestly felt like cheating.",
//     name: "Sofia Lindqvist",
//     role: "Founder, Bloomtree",
//     initials: "SL",
//     hue: "from-amber-100 to-amber-500/60 text-amber-600",
//   },
//   {
//     quote:
//       "Outreach replies tripled. Prospects keep asking which agency writes our emails — it's Scout, drafting from their own funding announcements.",
//     name: "Marcus Chen",
//     role: "Head of Growth, Framehouse",
//     initials: "MC",
//     hue: "from-violet-200 to-violet-400 text-violet-800",
//   },
//   {
//     quote:
//       "Setup was genuinely three minutes. Pasted our URL, answered five questions, and the discovery feed started filling up while I was still on the onboarding call.",
//     name: "Priya Nair",
//     role: "GTM Lead, Datawise",
//     initials: "PN",
//     hue: "from-leaf-200 to-leaf-400 text-leaf-900",
//   },
//   {
//     quote:
//       "As a solo founder, Scout is my entire outbound motion. It finds them, qualifies them, writes to them. I just take the meetings.",
//     name: "Tom Beckett",
//     role: "Founder, Corely",
//     initials: "TB",
//     hue: "from-amber-100 to-amber-500/60 text-amber-600",
//   },
// ];

// export function Testimonials() {
//   return (
//     <section className="bg-cream py-28">
//       <Container>
//         <SectionHeading
//           eyebrow="Testimonials"
//           title={
//             <>
//               Teams stopped prospecting.{" "}
//               <span className="serif-accent text-leaf-700">
//                 Pipelines didn't notice.
//               </span>
//             </>
//           }
//         />

//         <div className="mt-16 columns-1 gap-5 sm:columns-2 lg:columns-3">
//           {testimonials.map((t, i) => (
//             <motion.figure
//               key={t.name}
//               className={`mb-5 break-inside-avoid rounded-3xl border p-7 shadow-soft ${
//                 t.featured
//                   ? "border-leaf-200 bg-gradient-to-b from-leaf-50 to-white"
//                   : "border-ink/6 bg-white"
//               }`}
//               initial={{ opacity: 0, y: 24 }}
//               whileInView={{ opacity: 1, y: 0 }}
//               viewport={viewportOnce}
//               transition={{ duration: 0.7, ease: EASE, delay: (i % 3) * 0.08 }}
//             >
//               <blockquote className="text-[15px] leading-relaxed text-ink-soft">
//                 "{t.quote}"
//               </blockquote>
//               <figcaption className="mt-5 flex items-center gap-3">
//                 <span
//                   className={`flex size-10 items-center justify-center rounded-full bg-gradient-to-br text-xs font-bold ${t.hue}`}
//                 >
//                   {t.initials}
//                 </span>
//                 <div>
//                   <p className="text-sm font-semibold text-ink">{t.name}</p>
//                   <p className="text-[13px] text-mist">{t.role}</p>
//                 </div>
//               </figcaption>
//             </motion.figure>
//           ))}
//         </div>
//       </Container>
//     </section>
//   );
// }
