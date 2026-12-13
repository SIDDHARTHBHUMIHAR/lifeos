// A template re-mounts on every navigation, so each page plays its entrance animation.
export default function PageTransition({ children }: { children: React.ReactNode }) {
  return <div className="page-enter">{children}</div>;
}
