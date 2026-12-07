'use client';

import { useEffect, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner, EmptyState, HookChip, ScoreBadge, Card, Skeleton } from '@/components/ui';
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
    const autoRan = useRef(false);

    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const r = await api.listMatches(id);
                if (cancelled) return;
                setMatches(r.items);
                if (r.items.length === 0 && !autoRan.current) {
                    autoRan.current = true;
                    setRunning(true);
                    try {
                        const result = await api.runMatching(id, 10);
                        if (!cancelled) setMatches(result.items);
                    } catch (e) {
                        if (cancelled) return;
                        if (e instanceof ApiError && e.status === 409) setNeedsConfirm(true);
                        else setError(e instanceof ApiError ? e.message : String(e));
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
        return () => { cancelled = true; };
    }, [id]);

    async function onRun() {
        setRunning(true); setError(null); setNeedsConfirm(false);
        try {
            const r = await api.runMatching(id, 10);
            setMatches(r.items);
        } catch (e) {
            if (e instanceof ApiError && e.status === 409) setNeedsConfirm(true);
            else setError(e instanceof ApiError ? e.message : String(e));
        } finally { setRunning(false); }
    }

    async function onDraft(match: Match) {
        setDrafting(match.id); setError(null);
        try {
            if (!match.draft_id) await api.createDraft(match.id);
            router.push(`/matches/${match.id}`);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
            setDrafting(null);
        }
    }

    if (loading) {
        return (
            <div className="mx-auto max-w-5xl px-4 py-10 space-y-3">
                <Skeleton className="h-8 w-64" />
                {Array.from({ length: 3 }).map((_, i) => (
                    <Card key={i} className="p-4"><Skeleton className="h-24 w-full" /></Card>
                ))}
            </div>
        );
    }

    if (needsConfirm) {
        return (
            <div className="mx-auto max-w-3xl px-4 py-16">
                <Card className="p-8">
                    <EmptyState
                        title="Confirm your profile first"
                        description="We need your confirmed facts before we can rank founders."
                        action={<Link href={`/profiles/${id}`}><Button>Review profile →</Button></Link>}
                    />
                </Card>
            </div>
        );
    }

    const list = matches || [];

    return (
        <div className="min-h-[calc(100vh-56px)] bg-ink-50">
            <div className="mx-auto max-w-5xl px-4 py-10">
                <div className="animate-fade-in-up mb-8 flex flex-wrap items-center justify-between gap-3">
                    <div>
                        <h1 className="text-2xl font-bold text-ink-900">People worth reaching out to</h1>
                        <p className="mt-1 text-sm text-ink-500">
                            Ranked by shared college, city, past employers, skills, and interests.
                        </p>
                    </div>
                    <div className="flex gap-2">
                        <Button variant="secondary" onClick={onRun} disabled={running}>
                            {running ? <Spinner label="Matching…" /> : list.length ? 'Re-run' : 'Run matching'}
                        </Button>
                        <Link href={`/outreach/${id}`}>
                            <Button variant="ghost">Board →</Button>
                        </Link>
                    </div>
                </div>

                {error && <div className="mb-4"><Alert>{error}</Alert></div>}

                {running && list.length === 0 ? (
                    <Card className="p-10 text-center">
                        <Spinner label="Ranking founders against your profile…" size="md" />
                        <p className="mt-3 text-sm text-ink-500">
                            First run usually takes a few seconds. Subsequent runs are cached.
                        </p>
                    </Card>
                ) : list.length === 0 ? (
                    <Card className="p-8">
                        <EmptyState
                            title="No matches yet"
                            description="Run matching to rank the founder database against your profile."
                            action={<Button onClick={onRun} disabled={running}>Run matching</Button>}
                        />
                    </Card>
                ) : (
                    <ul className="stagger space-y-3" style={{ '--stagger-delay': '50ms' } as React.CSSProperties}>
                        {list.map((m, i) => (
                            <li key={m.id} style={{ '--i': i } as React.CSSProperties}>
                                <Card interactive className="p-5">
                                    <div className="flex gap-5">
                                        <div className="flex flex-col items-center gap-1.5">
                                            <ScoreBadge score={m.score} />
                                            <span className="text-[11px] font-medium text-ink-400">#{m.rank}</span>
                                        </div>
                                        <div className="min-w-0 flex-1">
                                            <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                                                <Link
                                                    href={`/founders/${m.founder.id}`}
                                                    className="text-[17px] font-semibold text-ink-900 transition-colors hover:text-brand-600"
                                                >
                                                    {m.founder.name}
                                                </Link>
                                                <span className="text-sm text-ink-500">
                          {m.founder.role} · {m.startup.name}
                        </span>
                                            </div>
                                            <p className="mt-1.5 text-sm leading-relaxed text-ink-700">{m.reason}</p>
                                            <div className="mt-2.5 flex flex-wrap gap-1.5">
                                                {m.hooks.map((h, j) => <HookChip key={j} kind={h.kind} label={h.label} />)}
                                            </div>
                                            <div className="mt-3.5 flex flex-wrap gap-2">
                                                <Button size="sm" variant="secondary" onClick={() => onDraft(m)} disabled={drafting === m.id}>
                                                    {drafting === m.id ? <Spinner label="Drafting…" /> : m.draft_id ? 'Open draft →' : 'Draft email'}
                                                </Button>
                                                <Link href={`/founders/${m.founder.id}`}>
                                                    <Button size="sm" variant="ghost">View profile</Button>
                                                </Link>
                                            </div>
                                        </div>
                                    </div>
                                </Card>
                            </li>
                        ))}
                    </ul>
                )}
            </div>
        </div>
    );
}