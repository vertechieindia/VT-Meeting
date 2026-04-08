import type { ReactNode } from 'react';

type Props = {
  children: ReactNode;
};

/** Full-viewport shell for the in-call experience (header + main + controls). */
export function CallLayout({ children }: Props) {
  return (
    <div className="flex min-h-screen flex-col bg-slate-950">
      {children}
    </div>
  );
}
