'use client';

import { useEffect, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner, EmptyState, HookChip, ScoreBadge } from '@/components/ui';
import type { Match } from '@/lib/types';

export default function MatchesPage({ params }: { params: { id: string } }) {
    const { id } = params;
    const router = useRouter();
    const [matches, setMatches] = useState<Match[] | null>(null);
    const [loading, setLoading] = useState(true);
    const [running, setRunning] = useState(false);
    const [drafting, setDrafting] = useState<string | null>(null);
    const [needsConfirm, setNeedsConfirm] = useState(false);
    const [error, setError] = useState<string | null>(null);

    // Guards against double-fire under React strict mode and fast refresh.
    const autoRan = useRef(false);

    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const r = await api.listMatches(id);
                if (cancelled) return;
                setMatches(r.items);

                // Auto-run once on first visit if there are no stored matches. A
                // confirmed profile that has never been matched returns [] here,
                // so this covers the normal confirm→matches flow as well as a
                // direct navigation from the header.
                if (r.items.length === 0 && !autoRan.current) {
                    autoRan.current = true;
                    setRunning(true);
                    try {
                        const result = await api.runMatching(id, 10);
                        if (!cancelled) setMatches(result.items);
                    } catch (e) {
                        if (cancelled) return;
                        if (e instanceof ApiError && e.status === 409) {
                            setNeedsConfirm(true);
                        } else {
                            setError(e instanceof ApiError ? e.message : String(e));
                        }
                    } finally {
                        if (!cancelled) setRunning(false);
                    }
                }
            } catch (e) {
                if (!cancelled) setError(e instanceof ApiError ? e.message : String(e));
            } finally {
                if (!cancelled) setLoading(false);
            }
        })();
        return () => {
            cancelled = true;
        };
    }, [id]);

    async function onRun() {
        setRunning(true);
        setError(null);
        setNeedsConfirm(false);
        try {
            const r = await api.runMatching(id, 10);
            setMatches(r.items);
        } catch (e) {
            if (e instanceof ApiError && e.status === 409) {
                setNeedsConfirm(true);
            } else {
                setError(e instanceof ApiError ? e.message : String(e));
            }
        } finally {
            setRunning(false);
        }
    }

    async function onDraft(match: Match) {
        setDrafting(match.id);
        setError(null);
        try {
            if (!match.draft_id) {
                await api.createDraft(match.id);
            }
            router.push(`/matches/${match.id}`);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
            setDrafting(null);
        }
    }

    if (loading) {
        return (
            <div className="mx-auto max-w-5xl px-4 py-16">
                <Spinner label="Loading matches…" />
            </div>
        );
    }

    if (needsConfirm) {
        return (
            <div className="min-h-[calc(100vh-56px)] bg-trello-bg">
                <div className="mx-auto max-w-3xl px-4 py-16">
                    <div className="rounded-xl bg-white p-8 shadow-card">
                        <EmptyState
                            title="Confirm your profile first"
                            description="We need your confirmed facts before we can rank founders. Review them on your profile page."
                            action={
                                <Link href={`/profiles/${id}`}>
                                    <Button>Review profile</Button>
                                </Link>
                            }
                        />
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div className="min-h-[calc(100vh-56px)] bg-trello-bg">
            <div className="mx-auto max-w-5xl px-4 py-8">
                <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
                    <div>
                        <h1 className="text-2xl font-bold text-trello-navy">People worth reaching out to</h1>
                        <p className="mt-1 text-sm text-trello-gray">
                            Ranked by shared college, city, past employers, skills and interests.
                        </p>
                    </div>
                    <div className="flex gap-2">
                        <Button variant="secondary" onClick={onRun} disabled={running}>
                            {running ? (
                                <Spinner label="Matching…" />
                            ) : matches?.length ? (
                                'Re-run matching'
                            ) : (
                                'Run matching'
                            )}
                        </Button>
                        <Link href={`/outreach/${id}`}>
                            <Button variant="ghost">Board →</Button>
                        </Link>
                    </div>
                </div>

                {error && (
                    <div className="mb-4">
                        <Alert>{error}</Alert>
                    </div>
                )}

                {running && (!matches || matches.length === 0) ? (
                    <div className="rounded-xl bg-white p-8 shadow-card">
                        <div className="flex flex-col items-center justify-center gap-3 py-8">
                            <Spinner label="Ranking founders against your profile…" />
                            <p className="text-sm text-trello-gray">
                                This usually takes a few seconds the first time. Subsequent runs are cached.
                            </p>
                        </div>
                    </div>
                ) : !matches || matches.length === 0 ? (
                    <div className="rounded-xl bg-white p-8 shadow-card">
                        <EmptyState
                            title="No matches yet"
                            description="Run matching to rank the founder database against your profile."
                            action={
                                <Button onClick={onRun} disabled={running}>
                                    {running ? 'Matching…' : 'Run matching'}
                                </Button>
                            }
                        />
                    </div>
                ) : (
                    <ul className="space-y-3">
                        {matches.map((m) => (
                            <li
                                key={m.id}
                                className="rounded-xl bg-white p-4 shadow-card transition-shadow hover:shadow-card-hover"
                            >
                                <div className="flex gap-4">
                                    <div className="flex flex-col items-center gap-1">
                                        <ScoreBadge score={m.score} />
                                        <span className="text-xs text-trello-gray">#{m.rank}</span>
                                    </div>
                                    <div className="min-w-0 flex-1">
                                        <div className="flex flex-wrap items-baseline gap-2">
                                            <Link
                                                href={`/founders/${m.founder.id}`}
                                                className="text-lg font-semibold text-trello-navy hover:text-trello-blue"
                                            >
                                                {m.founder.name}
                                            </Link>
                                            <span className="text-sm text-trello-gray">{m.founder.role}</span>
                                            <span className="text-sm text-trello-gray">· {m.startup.name}</span>
                                        </div>
                                        <p className="mt-1 text-sm text-trello-navy/80">{m.reason}</p>
                                        <div className="mt-2 flex flex-wrap gap-1.5">
                                            {m.hooks.map((h, i) => (
                                                <HookChip key={i} kind={h.kind} label={h.label} />
                                            ))}
                                        </div>
                                        <div className="mt-3 flex flex-wrap gap-2">
                                            <Button
                                                size="sm"
                                                variant="secondary"
                                                onClick={() => onDraft(m)}
                                                disabled={drafting === m.id}
                                            >
                                                {drafting === m.id ? (
                                                    <Spinner label="Drafting…" />
                                                ) : m.draft_id ? (
                                                    'Open draft'
                                                ) : (
                                                    'Draft email'
                                                )}
                                            </Button>
                                            <Link href={`/founders/${m.founder.id}`}>
                                                <Button size="sm" variant="ghost">
                                                    View profile
                                                </Button>
                                            </Link>
                                        </div>
                                    </div>
                                </div>
                            </li>
                        ))}
                    </ul>
                )}
            </div>
        </div>
    );
}