import { cn } from "@/lib/utils";

export default function Divider({ className }: { className?: string }) {
  return (
    <div className={cn("my-5 h-[1px] w-full bg-muted relative", className)}>
      <div className="h-[6px] w-[6px] bg-card border border-input rounded-full absolute top-[-3px] right-0"/>
      <div className="h-[6px] w-[6px] bg-card border border-input rounded-full absolute top-[-3px] left-0"/>
    </div>
  );
}
