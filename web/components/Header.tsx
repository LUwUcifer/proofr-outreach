'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useEffect, useState } from 'react';

export function Header() {
    const pathname = usePathname();
    const [profileId, setProfileId] = useState<string | null>(null);

    useEffect(() => {
        // Prefer a profile id from the URL; fall back to the last one used.
        const match = pathname.match(/^\/(?:profiles|outreach)\/([0-9a-f]{32})/);
        if (match) {
            localStorage.setItem('proofr:lastProfile', match[1]);
            setProfileId(match[1]);
        } else {
            setProfileId(localStorage.getItem('proofr:lastProfile'));
        }
    }, [pathname]);

    return (
        <header className="sticky top-0 z-30 bg-trello-blue text-white shadow-card">
            <div className="mx-auto flex max-w-7xl items-center gap-6 px-4 py-2.5">
                <Link href="/" className="flex items-center gap-2 text-lg font-bold tracking-tight hover:opacity-90">
                    <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
                        <rect x="3" y="4" width="18" height="16" rx="2" opacity=".35" />
                        <rect x="5" y="6" width="6" height="12" rx="1" />
                        <rect x="13" y="6" width="6" height="7" rx="1" />
                    </svg>
                    Proofr
                </Link>
                <nav className="flex items-center gap-1 text-sm">
                    <Link href="/" className="rounded px-2.5 py-1.5 font-medium hover:bg-white/10">
                        New
                    </Link>
                    {profileId && (
                        <>
                            <Link
                                href={`/profiles/${profileId}/matches`}
                                className="rounded px-2.5 py-1.5 font-medium hover:bg-white/10"
                            >
                                Matches
                            </Link>
                            <Link
                                href={`/outreach/${profileId}`}
                                className="rounded px-2.5 py-1.5 font-medium hover:bg-white/10"
                            >
                                Board
                            </Link>
                        </>
                    )}
                </nav>
            </div>
        </header>
    );
}