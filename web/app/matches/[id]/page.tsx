'use client';

import { useEffect, useState } from 'react';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner, EmptyState } from '@/components/ui';
import type { Draft, TestSendResult } from '@/lib/types';

export default function DraftPage({ params }: { params: { id: string } }) {
    const { id } = params;
    const [draft, setDraft] = useState<Draft | null>(null);
    const [loading, setLoading] = useState(true);
    const [generating, setGenerating] = useState(false);
    const [saving, setSaving] = useState(false);
    const [sending, setSending] = useState(false);
    const [subject, setSubject] = useState('');
    const [body, setBody] = useState('');
    const [sent, setSent] = useState<TestSendResult | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [notFound, setNotFound] = useState(false);

    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const d = await api.getDraft(id);
                if (!cancelled) {
                    setDraft(d);
                    setSubject(d.subject);
                    setBody(d.edited_body || d.body);
                }
            } catch (e) {
                if (e instanceof ApiError && e.status === 404) setNotFound(true);
                else setError(e instanceof ApiError ? e.message : String(e));
            } finally { if (!cancelled) setLoading(false); }
        })();
        return () => { cancelled = true; };
    }, [id]);

    async function onGenerate(force = false) {
        setGenerating(true); setError(null); setNotFound(false);
        try {
            const d = await api.createDraft(id, force);
            setDraft(d);
            setSubject(d.subject);
            setBody(d.edited_body || d.body);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setGenerating(false); }
    }

    async function onSave() {
        if (!draft) return;
        setSaving(true); setError(null);
        try {
            const d = await api.updateDraft(draft.id, subject, body);
            setDraft(d);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setSaving(false); }
    }

    async function onSend() {
        if (!draft) return;
        setSending(true); setError(null);
        try {
            const r = await api.testSend(draft.id);
            setSent(r);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setSending(false); }
    }

    if (loading) return <div className="mx-auto max-w-3xl px-4 py-16"><Spinner label="Loading…" /></div>;

    if (notFound) {
        return (
            <div className="mx-auto max-w-3xl px-4 py-16">
                <div className="rounded-xl bg-white p-8 shadow-card">
                    <EmptyState
                        title="No draft yet"
                        description="Generate a personalised email based on the shared facts between you and this founder."
                        action={<Button onClick={() => onGenerate(false)} disabled={generating}>{generating ? 'Generating…' : 'Generate draft'}</Button>}
                    />
                </div>
                {error && <div className="mt-4"><Alert>{error}</Alert></div>}
            </div>
        );
    }

    if (!draft) return <div className="mx-auto max-w-3xl px-4 py-16"><Alert>{error || 'Draft not found'}</Alert></div>;

    const report = draft.validator_report;
    const canSend = report.ok;

    return (
        <div className="min-h-[calc(100vh-56px)] bg-trello-bg">
            <div className="mx-auto max-w-3xl px-4 py-8">
                <div className="mb-4 flex items-center justify-between">
                    <Button variant="ghost" onClick={() => window.history.back()}>← Back</Button>
                    <div className="flex items-center gap-2 text-xs text-trello-gray">
                        <span>Generator: <strong className="text-trello-navy">{draft.generator}</strong></span>
                    </div>
                </div>

                {draft.fallback_reason && (
                    <div className="mb-4"><Alert variant="info">{draft.fallback_reason}</Alert></div>
                )}

                {error && <div className="mb-4"><Alert>{error}</Alert></div>}

                {sent && (
                    <div className="mb-4">
                        <Alert variant="success">
                            Sent to <strong>{sent.sent_to}</strong>.
                            {sent.mailpit_url && (
                                <> <a href={sent.mailpit_url} target="_blank" rel="noreferrer" className="underline">Open Mailpit</a></>
                            )}
                        </Alert>
                    </div>
                )}

                {!report.ok && report.issues && report.issues.length > 0 && (
                    <div className="mb-4 rounded-lg border border-trello-red/30 bg-trello-red/5 p-3 text-sm">
                        <p className="font-medium text-trello-red">The validator flagged these claims:</p>
                        <ul className="mt-1 space-y-1 text-trello-navy">
                            {report.issues.map((issue, i) => (
                                <li key={i} className="flex gap-2">
                  <span className={`rounded px-1.5 py-0.5 text-xs font-medium ${issue.severity === 'error' ? 'bg-trello-red text-white' : 'bg-trello-yellow text-trello-navy'}`}>
                    {issue.severity}
                  </span>
                                    <span><strong>{issue.claim}</strong> — {issue.message}</span>
                                </li>
                            ))}
                        </ul>
                    </div>
                )}

                <div className="rounded-xl bg-white p-6 shadow-card">
                    <label className="mb-3 block">
                        <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-trello-gray">Subject</span>
                        <input
                            type="text"
                            value={subject}
                            onChange={e => setSubject(e.target.value)}
                            maxLength={200}
                            className="block w-full rounded border border-trello-bg-hover-2 px-3 py-2 text-sm focus:border-trello-blue"
                        />
                    </label>

                    <label className="block">
                        <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-trello-gray">Body</span>
                        <textarea
                            value={body}
                            onChange={e => setBody(e.target.value)}
                            rows={14}
                            maxLength={5000}
                            className="block w-full rounded border border-trello-bg-hover-2 px-3 py-2 font-mono text-sm focus:border-trello-blue"
                        />
                    </label>

                    <div className="mt-4 flex flex-wrap items-center gap-2">
                        <Button onClick={onSave} disabled={saving} variant="secondary">
                            {saving ? 'Saving…' : 'Save edits'}
                        </Button>
                        <Button onClick={onSend} disabled={!canSend || sending}>
                            {sending ? 'Sending…' : 'Test-send to yourself'}
                        </Button>
                        <Button onClick={() => onGenerate(true)} disabled={generating} variant="ghost">
                            {generating ? 'Regenerating…' : 'Regenerate'}
                        </Button>
                    </div>
                    {!canSend && (
                        <p className="mt-2 text-xs text-trello-red">
                            Fix the flagged claims above before sending. The validator blocks unverified names, colleges and companies.
                        </p>
                    )}
                </div>
            </div>
        </div>
    );
}