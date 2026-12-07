'use client';

import { useEffect, useState } from 'react';
import { api, ApiError } from '@/lib/api';
import { Alert, Spinner, Button } from '@/components/ui';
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
    const sourceList = Object.entries(sources);

    return (
        <div className="min-h-[calc(100vh-56px)] bg-trello-bg">
            <div className="mx-auto max-w-3xl px-4 py-8">
                <div className="mb-4">
                    <Button variant="ghost" onClick={() => window.history.back()}>← Back</Button>
                </div>

                <div className="rounded-xl bg-white p-6 shadow-card">
                    <div className="mb-4 flex items-start justify-between gap-3">
                        <div>
                            <h1 className="text-2xl font-bold text-trello-navy">{founder.name}</h1>
                            <p className="text-sm text-trello-gray">{founder.role}</p>
                        </div>
                        {founder.profile_url && (
                            <a href={founder.profile_url} target="_blank" rel="noreferrer" className="text-sm text-trello-blue hover:underline">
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
                        <div className="mt-5">
                            <h3 className="mb-1 text-xs font-semibold uppercase tracking-wide text-trello-gray">About</h3>
                            <p className="text-sm text-trello-navy/90">{founder.bio}</p>
                        </div>
                    )}

                    {founder.experience.length > 0 && (
                        <div className="mt-5">
                            <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-trello-gray">Experience</h3>
                            <ul className="space-y-1 text-sm">
                                {founder.experience.map((e, i) => (
                                    <li key={i} className="flex justify-between gap-3 border-b border-trello-bg pb-1">
                                        <span><span className="font-medium text-trello-navy">{e.role}</span> · {e.company}</span>
                                        <span className="text-trello-gray">{e.years}</span>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    )}

                    {sourceList.length > 0 && (
                        <div className="mt-5">
                            <h3 className="mb-1 text-xs font-semibold uppercase tracking-wide text-trello-gray">Sources</h3>
                            <ul className="space-y-1 text-xs">
                                {sourceList.map(([field, url]) => (
                                    <li key={field} className="flex gap-2">
                                        <span className="text-trello-gray">{field}:</span>
                                        <a href={url} target="_blank" rel="noreferrer" className="truncate text-trello-blue hover:underline">{url}</a>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    )}
                </div>

                <div className="mt-6 rounded-xl bg-white p-6 shadow-card">
                    <h2 className="text-lg font-semibold text-trello-navy">{founder.startup.name}</h2>
                    <p className="mt-1 text-sm text-trello-gray">{founder.startup.one_liner}</p>
                    <div className="mt-3 grid gap-3 text-sm sm:grid-cols-3">
                        <Section title="Sector">{founder.startup.sector || '—'}</Section>
                        <Section title="Stage">{founder.startup.stage || '—'}</Section>
                        <Section title="City">{founder.startup.city || '—'}</Section>
                    </div>
                    {founder.startup.tech_stack.length > 0 && (
                        <div className="mt-3">
                            <h3 className="mb-1 text-xs font-semibold uppercase tracking-wide text-trello-gray">Tech stack</h3>
                            <p className="text-sm">{founder.startup.tech_stack.join(', ')}</p>
                        </div>
                    )}
                    {founder.startup.why_picked && (
                        <div className="mt-3 rounded bg-trello-bg p-3 text-xs text-trello-navy/80">
                            <strong className="text-trello-navy">Why we picked it:</strong> {founder.startup.why_picked}
                        </div>
                    )}
                </div>
            </div>
        </div>
    );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
    return (
        <div>
            <h3 className="mb-0.5 text-xs font-semibold uppercase tracking-wide text-trello-gray">{title}</h3>
            <div className="text-sm text-trello-navy">{children}</div>
        </div>
    );
}