import { cn } from "@/lib/cn";

export function LogoMark({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        "flex size-7 items-center justify-center rounded-[9px] bg-gradient-to-br from-leaf-400 to-leaf-700 shadow-[inset_0_1px_0_rgb(255_255_255/0.35)]",
        className
      )}
    >
      <svg viewBox="0 0 24 24" fill="none" className="size-4 text-white">
        <path
          d="M12 2.5c.9 4.9 4.6 8.6 9.5 9.5-4.9.9-8.6 4.6-9.5 9.5-.9-4.9-4.6-8.6-9.5-9.5 4.9-.9 8.6-4.6 9.5-9.5Z"
          fill="currentColor"
        />
      </svg>
    </span>
  );
}

export function Logo({
  className,
  dark = false,
}: {
  className?: string;
  dark?: boolean;
}) {
  return (
    <span className={cn("flex items-center gap-2.5", className)}>
      <LogoMark />
      <span
        className={cn(
          "text-[19px] font-semibold tracking-tight",
          dark ? "text-white" : "text-ink"
        )}
      >
        Scout
      </span>
    </span>
  );
}
