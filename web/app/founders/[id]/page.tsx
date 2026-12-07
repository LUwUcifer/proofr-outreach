'use client';

import { useEffect, useState } from 'react';
import { api, ApiError } from '@/lib/api';
import { Alert, Spinner, Button, Card, Badge } from '@/components/ui';
import type { FounderDetail } from '@/lib/types';

export default function FounderPage({ params }: { params: { id: string } }) {
    const { id } = params;
    const [founder, setFounder] = useState<FounderDetail | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        api.getFounder(parseInt(id))
            .then(setFounder)
            .catch(e => setError(e instanceof ApiError ? e.message : String(e)))
            .finally(() => setLoading(false));
    }, [id]);

    if (loading) return <div className="mx-auto max-w-3xl px-4 py-16"><Spinner label="Loading profile…" /></div>;
    if (!founder) return <div className="mx-auto max-w-3xl px-4 py-16"><Alert>{error || 'Founder not found'}</Alert></div>;

    const sources = founder.source_urls || {};

    return (
        <div className="min-h-[calc(100vh-56px)] bg-ink-50">
            <div className="mx-auto max-w-3xl px-4 py-8">
                <div className="mb-4 animate-fade-in">
                    <Button variant="ghost" size="sm" onClick={() => window.history.back()}>← Back</Button>
                </div>

                <Card className="animate-fade-in-up p-6">
                    <div className="mb-5 flex items-start justify-between gap-3">
                        <div>
                            <h1 className="text-2xl font-bold text-ink-900">{founder.name}</h1>
                            <p className="text-sm text-ink-500">{founder.role}</p>
                        </div>
                        {founder.profile_url && (
                            <a
                                href={founder.profile_url}
                                target="_blank"
                                rel="noreferrer"
                                className="text-sm font-medium text-brand-600 hover:text-brand-700"
                            >
                                LinkedIn ↗
                            </a>
                        )}
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <Section title="Based in">{founder.city || '—'}</Section>
                        <Section title="College">{founder.college || '—'}</Section>
                        <Section title="Previous companies">
                            {founder.past_companies.length ? founder.past_companies.join(', ') : '—'}
                        </Section>
                        <Section title="Interests">
                            {founder.interests.length ? founder.interests.join(', ') : '—'}
                        </Section>
                    </div>

                    {founder.bio && (
                        <div className="mt-6">
                            <h3 className="mb-1.5 text-[11px] font-semibold uppercase tracking-wider text-ink-400">About</h3>
                            <p className="text-sm leading-relaxed text-ink-700">{founder.bio}</p>
                        </div>
                    )}

                    {founder.experience.length > 0 && (
                        <div className="mt-6">
                            <h3 className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-ink-400">Experience</h3>
                            <ul className="divide-y divide-ink-100">
                                {founder.experience.map((e, i) => (
                                    <li key={i} className="flex justify-between gap-3 py-2 text-sm">
                                        <span><span className="font-medium text-ink-900">{e.role}</span> · {e.company}</span>
                                        <span className="text-ink-500 tabular-nums">{e.years}</span>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    )}

                    {Object.keys(sources).length > 0 && (
                        <div className="mt-6">
                            <h3 className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-ink-400">Sources</h3>
                            <ul className="space-y-1 text-xs">
                                {Object.entries(sources).map(([field, url]) => (
                                    <li key={field} className="flex gap-2">
                                        <span className="text-ink-500">{field}:</span>
                                        <a href={url} target="_blank" rel="noreferrer" className="truncate text-brand-600 hover:underline">{url}</a>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    )}
                </Card>

                <Card className="animate-fade-in-up mt-5 p-6" >
                    <div className="mb-1 flex items-center gap-2">
                        <h2 className="text-lg font-semibold text-ink-900">{founder.startup.name}</h2>
                        {founder.startup.sector && <Badge tone="brand">{founder.startup.sector}</Badge>}
                        {founder.startup.stage && <Badge>{founder.startup.stage}</Badge>}
                    </div>
                    <p className="text-sm text-ink-500">{founder.startup.one_liner}</p>

                    <div className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
                        <Section title="City">{founder.startup.city || '—'}</Section>
                        <Section title="Team">{founder.startup.team_size || '—'}</Section>
                    </div>

                    {founder.startup.tech_stack.length > 0 && (
                        <div className="mt-4">
                            <h3 className="mb-1.5 text-[11px] font-semibold uppercase tracking-wider text-ink-400">Tech stack</h3>
                            <div className="flex flex-wrap gap-1.5">
                                {founder.startup.tech_stack.map((t, i) => <Badge key={i} tone="neutral">{t}</Badge>)}
                            </div>
                        </div>
                    )}

                    {founder.startup.why_picked && (
                        <div className="mt-4 rounded-lg bg-ink-50 p-3 text-xs leading-relaxed text-ink-600">
                            <strong className="text-ink-900">Why we picked it:</strong> {founder.startup.why_picked}
                        </div>
                    )}
                </Card>
            </div>
        </div>
    );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
    return (
        <div>
            <h3 className="mb-1 text-[11px] font-semibold uppercase tracking-wider text-ink-400">{title}</h3>
            <div className="text-sm text-ink-900">{children}</div>
        </div>
    );
}