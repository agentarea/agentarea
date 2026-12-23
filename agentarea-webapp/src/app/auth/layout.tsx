export default function AuthLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <div
      className="flex min-h-screen items-center justify-center relative"
      style={{
        background: `
          radial-gradient(circle, hsl(var(--input) / 0.3) 1px, transparent 1px)
        `,
        backgroundSize: "24px 24px",
        backgroundPosition: "0 0",
      }}
    >
      {children}
    </div>
  );
}
