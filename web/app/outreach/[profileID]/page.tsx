'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { api, ApiError } from '@/lib/api';
import { Alert, Spinner, EmptyState } from '@/components/ui';
import type { OutreachItem } from '@/lib/types';

const COLUMNS: { key: OutreachItem['status']; title: string; dot: string }[] = [
    { key: 'drafted', title: 'Drafted', dot: 'bg-ink-400' },
    { key: 'test_sent', title: 'Test sent', dot: 'bg-brand-500' },
    { key: 'replied', title: 'Replied', dot: 'bg-success-500' },
    { key: 'follow_up', title: 'Follow up', dot: 'bg-warn-500' },
    { key: 'closed', title: 'Closed', dot: 'bg-danger-500' },
];

export default function OutreachPage({ params }: { params: { profileId: string } }) {
    const { profileId } = params;
    const [items, setItems] = useState<OutreachItem[] | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        api.listOutreach(profileId)
            .then(r => setItems(r.items))
            .catch(e => setError(e instanceof ApiError ? e.message : String(e)))
            .finally(() => setLoading(false));
    }, [profileId]);

    if (loading) {
        return (
            <div className="surface-dark min-h-[calc(100vh-56px)]">
                <div className="mx-auto max-w-7xl px-4 py-16"><Spinner label="Loading board…" /></div>
            </div>
        );
    }

    const grouped = COLUMNS.map(col => ({
        ...col,
        cards: (items || []).filter(i => i.status === col.key),
    }));

    return (
        <div className="surface-dark min-h-[calc(100vh-56px)]">
            <div className="mx-auto max-w-7xl px-4 py-8">
                <div className="animate-fade-in-up mb-6 flex flex-wrap items-center justify-between gap-3">
                    <div>
                        <h1 className="text-2xl font-bold text-white">Outreach board</h1>
                        <p className="mt-1 text-sm text-white/60">Who you&apos;ve contacted, and what happened next.</p>
                    </div>
                    <Link
                        href={`/profiles/${profileId}/matches`}
                        className="rounded-lg border border-white/15 bg-white/5 px-3 py-1.5 text-sm font-medium text-white backdrop-blur transition-colors hover:bg-white/10"
                    >
                        ← Back to matches
                    </Link>
                </div>

                {error && <div className="mb-4"><Alert>{error}</Alert></div>}

                {items && items.length === 0 ? (
                    <div className="rounded-xl bg-white/95 p-8 shadow-xl backdrop-blur">
                        <EmptyState
                            title="Nothing on the board yet"
                            description="Draft and test-send your first email from the matches page."
                            action={
                                <Link href={`/profiles/${profileId}/matches`}>
                                    <button className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-brand-700">
                                        Go to matches →
                                    </button>
                                </Link>
                            }
                        />
                    </div>
                ) : (
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3 xl:grid-cols-5">
                        {grouped.map((col, colIdx) => (
                            <div
                                key={col.key}
                                className="glass animate-fade-in-up rounded-xl border border-white/10 p-3"
                                style={{ animationDelay: `${colIdx * 60}ms` }}
                            >
                                <div className="mb-3 flex items-center justify-between px-1">
                                    <div className="flex items-center gap-2">
                                        <span className={`h-2 w-2 rounded-full ${col.dot}`} />
                                        <h3 className="text-sm font-semibold text-white">{col.title}</h3>
                                    </div>
                                    <span className="rounded bg-white/10 px-1.5 py-0.5 text-[11px] font-medium text-white/70 tabular-nums">
                    {col.cards.length}
                  </span>
                                </div>
                                <ul className="stagger space-y-2" style={{ '--stagger-delay': '40ms' } as React.CSSProperties}>
                                    {col.cards.length === 0 && (
                                        <li className="rounded-lg border border-dashed border-white/15 p-4 text-center text-xs text-white/40">
                                            Empty
                                        </li>
                                    )}
                                    {col.cards.map((card, i) => (
                                        <li key={card.id} style={{ '--i': i } as React.CSSProperties}>
                                            <Link
                                                href={`/matches/${card.match_id}`}
                                                className="group block rounded-lg bg-white p-3 shadow-md transition-all duration-200 hover:-translate-y-0.5 hover:shadow-xl"
                                            >
                                                <p className="text-sm font-semibold text-ink-900 group-hover:text-brand-600">
                                                    {card.founder_name}
                                                </p>
                                                <p className="text-xs text-ink-500">{card.startup_name}</p>
                                                <p className="mt-1.5 truncate text-xs text-ink-700">{card.subject}</p>
                                            </Link>
                                        </li>
                                    ))}
                                </ul>
                            </div>
                        ))}
                    </div>
                )}
            </div>
        </div>
    );
}