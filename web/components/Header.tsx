'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useEffect, useState } from 'react';

export function Header() {
    const pathname = usePathname();
    const [profileId, setProfileId] = useState<string | null>(null);

    useEffect(() => {
        const match = pathname.match(/^\/(?:profiles|outreach)\/([0-9a-f]{32})/);
        if (match) {
            localStorage.setItem('proofr:lastProfile', match[1]);
            setProfileId(match[1]);
        } else {
            setProfileId(localStorage.getItem('proofr:lastProfile'));
        }
    }, [pathname]);

    const isActive = (href: string) =>
        href === '/' ? pathname === '/' : pathname.startsWith(href.split('/').slice(0, 3).join('/'));

    return (
        <header className="sticky top-0 z-30 border-b border-white/10 surface-dark text-white">
            <div className="mx-auto flex h-14 max-w-7xl items-center gap-6 px-4">
                <Link href="/" className="group flex items-center gap-2 text-[15px] font-semibold tracking-tight transition-opacity hover:opacity-80">
          <span className="flex h-7 w-7 items-center justify-center rounded-md bg-brand-600 shadow-brand-glow transition-transform duration-200 group-hover:scale-105">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
              <rect x="3" y="4" width="18" height="16" rx="2" opacity=".35" />
              <rect x="5" y="6" width="6" height="12" rx="1" />
              <rect x="13" y="6" width="6" height="7" rx="1" />
            </svg>
          </span>
                    Proofr
                </Link>

                <nav className="flex items-center gap-0.5 text-[13px]">
                    <NavLink href="/" active={isActive('/')}>New</NavLink>
                    {profileId && (
                        <>
                            <NavLink href={`/profiles/${profileId}/matches`} active={pathname.includes('/matches')}>
                                Matches
                            </NavLink>
                            <NavLink href={`/outreach/${profileId}`} active={pathname.startsWith('/outreach')}>
                                Board
                            </NavLink>
                        </>
                    )}
                </nav>
            </div>
        </header>
    );
}

function NavLink({
                     href, active, children,
                 }: {
    href: string;
    active?: boolean;
    children: React.ReactNode;
}) {
    return (
        <Link
            href={href}
            className={`rounded-md px-2.5 py-1.5 font-medium transition-colors duration-150 ${
                active ? 'bg-white/10 text-white' : 'text-white/70 hover:bg-white/5 hover:text-white'
            }`}
        >
            {children}
        </Link>
    );
}