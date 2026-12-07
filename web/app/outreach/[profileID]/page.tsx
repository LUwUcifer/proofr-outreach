'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { api, ApiError } from '@/lib/api';
import { Alert, Spinner, EmptyState } from '@/components/ui';
import type { OutreachItem } from '@/lib/types';

const COLUMNS: { key: OutreachItem['status']; title: string; border: string }[] = [
    { key: 'drafted', title: 'Drafted', border: 'border-t-trello-gray' },
    { key: 'test_sent', title: 'Test sent', border: 'border-t-trello-blue' },
    { key: 'replied', title: 'Replied', border: 'border-t-trello-green' },
    { key: 'follow_up', title: 'Follow up', border: 'border-t-trello-yellow' },
    { key: 'closed', title: 'Closed', border: 'border-t-trello-red' },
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
            <div className="board-bg">
                <div className="mx-auto max-w-7xl px-4 py-16"><Spinner label="Loading board…" /></div>
            </div>
        );
    }

    const grouped = COLUMNS.map(col => ({
        ...col,
        cards: (items || []).filter(i => i.status === col.key),
    }));

    return (
        <div className="board-bg">
            <div className="mx-auto max-w-7xl px-4 py-6">
                <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="text-white">
                        <h1 className="text-2xl font-bold">Outreach board</h1>
                        <p className="text-sm text-white/80">Who you&apos;ve contacted and what happened next.</p>
                    </div>
                    <Link
                        href={`/profiles/${profileId}/matches`}
                        className="rounded bg-white/20 px-3 py-1.5 text-sm font-medium text-white hover:bg-white/30"
                    >
                        ← Back to matches
                    </Link>
                </div>

                {error && <div className="mb-4"><Alert>{error}</Alert></div>}

                {items && items.length === 0 ? (
                    <div className="rounded-xl bg-white p-8 shadow-list">
                        <EmptyState
                            title="Nothing on the board yet"
                            description="Draft and test-send your first email from the matches page."
                        />
                    </div>
                ) : (
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3 xl:grid-cols-5">
                        {grouped.map(col => (
                            <div key={col.key} className="rounded-lg bg-trello-bg/95 shadow-list">
                                <div className={`border-t-4 ${col.border} px-3 py-2`}>
                                    <div className="flex items-center justify-between">
                                        <h3 className="text-sm font-semibold text-trello-navy">{col.title}</h3>
                                        <span className="rounded bg-trello-bg-hover px-1.5 text-xs font-medium text-trello-gray">
                      {col.cards.length}
                    </span>
                                    </div>
                                </div>
                                <ul className="space-y-2 p-2">
                                    {col.cards.length === 0 && (
                                        <li className="rounded border border-dashed border-trello-bg-hover-2 p-3 text-center text-xs text-trello-gray">
                                            Nothing here
                                        </li>
                                    )}
                                    {col.cards.map(card => (
                                        <li key={card.id}>
                                            <Link
                                                href={`/matches/${card.match_id}`}
                                                className="block rounded bg-white p-3 shadow-card transition-shadow hover:shadow-card-hover"
                                            >
                                                <p className="text-sm font-semibold text-trello-navy">{card.founder_name}</p>
                                                <p className="text-xs text-trello-gray">{card.startup_name}</p>
                                                <p className="mt-1 truncate text-xs text-trello-navy/80">{card.subject}</p>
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