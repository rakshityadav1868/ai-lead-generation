export function PaperPlaneIllustration() {
  return (
    <svg viewBox="0 0 150 90" fill="none" aria-hidden className="h-full w-auto">
      <ellipse cx="80" cy="82" rx="46" ry="5" fill="rgba(23, 23, 23, 0.14)" />
      {/* climbing trail */}
      <circle cx="20" cy="74" r="3" fill="var(--md-ref-primary-80)" opacity={0.55} />
      <circle cx="36" cy="67" r="3" fill="var(--md-ref-primary-80)" opacity={0.75} />
      <circle cx="52" cy="59" r="3" fill="var(--md-ref-primary-80)" opacity={0.9} />
      {/* folded plane: near-white top wing, pastel keel, soft inner fold */}
      <path d="M138 16 L100 52 L106 74 Z" fill="var(--md-ref-primary-70)" />
      <path d="M138 16 L100 52 L112 55 Z" fill="var(--md-ref-primary-80)" />
      <path d="M138 16 L68 46 L100 52 Z" fill="var(--md-ref-primary-95)" />
    </svg>
  );
}
